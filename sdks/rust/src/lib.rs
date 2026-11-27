use base64::engine::general_purpose::URL_SAFE_NO_PAD;
use base64::Engine;
use hmac::{Hmac, Mac};
use serde::{Deserialize, Serialize};
use sha2::Sha256;
use std::collections::HashMap;
use std::time::{SystemTime, UNIX_EPOCH};

type HmacSha256 = Hmac<Sha256>;

#[derive(Debug, Clone)]
pub struct ProLeadMeetClient {
    pub secret: String,
    pub api_key: Option<String>,
    pub project_id: Option<String>,
    pub api_url: String,
    pub client_url: String,
}

#[derive(Debug, Serialize, Deserialize)]
pub struct ParticipantClaims {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub project_id: Option<String>,
    pub room_code: String,
    pub name: String,
    pub role: String,
    pub recording_allowed: bool,
    pub exp: u64,
}

impl ProLeadMeetClient {
    pub fn new(secret: impl Into<String>) -> Self {
        Self {
            secret: secret.into(),
            api_key: None,
            project_id: None,
            api_url: "http://localhost:8085/api/v1".to_string(),
            client_url: "http://localhost:4201".to_string(),
        }
    }

    pub fn with_project_id(mut self, project_id: impl Into<String>) -> Self {
        self.project_id = Some(project_id.into());
        self
    }

    pub fn with_api_key(mut self, api_key: impl Into<String>) -> Self {
        self.api_key = Some(api_key.into());
        self
    }

    pub fn generate_token(
        &self,
        room_code: &str,
        name: &str,
        role: &str,
        recording_allowed: bool,
        ttl_seconds: u64,
    ) -> Result<String, String> {
        if self.secret.is_empty() {
            return Err("Secret is required".to_string());
        }

        let now = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .map_err(|e| e.to_string())?
            .as_secs();

        let claims = ParticipantClaims {
            project_id: self.project_id.clone(),
            room_code: room_code.trim().to_lowercase(),
            name: name.to_string(),
            role: role.to_string(),
            recording_allowed,
            exp: now + ttl_seconds,
        };

        let payload_json = serde_json::to_string(&claims).map_err(|e| e.to_string())?;
        let payload_b64 = URL_SAFE_NO_PAD.encode(payload_json.as_bytes());

        let mut mac = HmacSha256::new_from_slice(self.secret.as_bytes())
            .map_err(|e| e.to_string())?;
        mac.update(payload_b64.as_bytes());
        let sig_bytes = mac.finalize().into_bytes();
        let sig_b64 = URL_SAFE_NO_PAD.encode(sig_bytes);

        Ok(format!("plt_{}.{}", payload_b64, sig_b64))
    }

    pub fn build_room_url(
        &self,
        room_code: &str,
        token: Option<&str>,
        extra_params: Option<&HashMap<&str, &str>>,
    ) -> String {
        let mut u = format!("{}/room/{}", self.client_url.trim_end_matches('/'), room_code);
        let mut query = Vec::new();
        if let Some(t) = token {
            query.push(format!("token={}", t));
        }
        if let Some(params) = extra_params {
            for (k, v) in params {
                query.push(format!("{}={}", k, v));
            }
        }
        if !query.is_empty() {
            u.push('?');
            u.push_str(&query.join("&"));
        }
        u
    }

    pub fn verify_webhook_signature(
        payload: &[u8],
        signature_header: &str,
        secret: &str,
    ) -> bool {
        if secret.is_empty() || signature_header.is_empty() {
            return false;
        }

        let raw_sig = if let Some(sig) = signature_header.strip_prefix("sha256=") {
            sig
        } else {
            signature_header
        };

        let mut mac = match HmacSha256::new_from_slice(secret.as_bytes()) {
            Ok(m) => m,
            Err(_) => return false,
        };
        mac.update(payload);
        let expected_bytes = mac.finalize().into_bytes();
        let expected_hex = hex::encode(expected_bytes);

        expected_hex.eq_ignore_ascii_case(raw_sig)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_token_and_webhook() {
        let secret = "rust-super-secret-key-32-chars!";
        let client = ProLeadMeetClient::new(secret).with_project_id("proj-rust");

        let token = client
            .generate_token("pro-rust-room", "Ferris", "host", true, 3600)
            .expect("token generation should succeed");

        assert!(token.starts_with("plt_"));
        assert!(token.contains('.'));

        let mut params = HashMap::new();
        params.insert("watermark", "1");
        let room_url = client.build_room_url("pro-rust-room", Some(&token), Some(&params));
        assert!(room_url.contains("token=plt_"));
        assert!(room_url.contains("watermark=1"));

        let payload = b"{\"id\":\"evt-rust\",\"type\":\"room.closed\"}";
        let mut mac = HmacSha256::new_from_slice(secret.as_bytes()).unwrap();
        mac.update(payload);
        let sig = format!("sha256={}", hex::encode(mac.finalize().into_bytes()));

        assert!(ProLeadMeetClient::verify_webhook_signature(
            payload, &sig, secret
        ));
        assert!(!ProLeadMeetClient::verify_webhook_signature(
            payload,
            "sha256=invalid",
            secret
        ));
    }
}
