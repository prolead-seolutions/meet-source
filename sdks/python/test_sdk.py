import unittest
import hmac
import hashlib
from prolead_meet.client import ProLeadMeetClient

class TestProLeadMeetPython(unittest.TestCase):
    def test_token_and_webhook(self):
        secret = "py-super-secret-key-32-chars-long!"
        client = ProLeadMeetClient(secret=secret, project_id="p-py")

        token = client.generate_token(
            room_code="pro-test-py",
            name="Charlie",
            role="speaker",
            recording_allowed=True
        )

        self.assertTrue(token.startswith("plt_"))
        self.assertIn(".", token)

        room_url = client.build_room_url("pro-test-py", token, {"watermark": "1"})
        self.assertIn("token=plt_", room_url)
        self.assertIn("watermark=1", room_url)

        payload = b'{"id":"evt-1","type":"room.closed"}'
        sig = "sha256=" + hmac.new(secret.encode("utf-8"), payload, hashlib.sha256).hexdigest()

        self.assertTrue(ProLeadMeetClient.verify_webhook_signature(payload, sig, secret))
        self.assertFalse(ProLeadMeetClient.verify_webhook_signature(payload, "sha256=invalid", secret))

if __name__ == "__main__":
    unittest.main()
