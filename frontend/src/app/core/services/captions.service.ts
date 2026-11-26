import { Injectable, signal } from '@angular/core';

@Injectable({
  providedIn: 'root'
})
export class CaptionsService {
  readonly isCaptionsEnabled = signal<boolean>(false);
  readonly currentCaption = signal<{ speaker: string; text: string } | null>(null);
  readonly capturedTranscripts = signal<string[]>([]);
  readonly captionLanguage = signal<string>('en');
  readonly translatedCaption = signal<{ speaker: string; text: string; lang: string } | null>(null);

  private speechRecognizer: any = null;

  toggleCaptions(displayName: string, onEmit: (text: string, isFinal: boolean) => void): boolean {
    const nextState = !this.isCaptionsEnabled();
    this.isCaptionsEnabled.set(nextState);

    const SpeechRecognitionClass =
      typeof window !== 'undefined'
        ? (window as any).SpeechRecognition || (window as any).webkitSpeechRecognition
        : null;

    if (!SpeechRecognitionClass) {
      if (nextState) {
        this.currentCaption.set({ speaker: displayName, text: 'Live captions active.' });
      } else {
        this.currentCaption.set(null);
      }
      return nextState;
    }

    if (nextState) {
      try {
        this.speechRecognizer = new SpeechRecognitionClass();
        this.speechRecognizer.continuous = true;
        this.speechRecognizer.interimResults = true;
        this.speechRecognizer.lang = 'en-US';

        this.speechRecognizer.onresult = (event: any) => {
          let interimTranscript = '';
          let finalTranscript = '';

          for (let i = event.resultIndex; i < event.results.length; ++i) {
            if (event.results[i].isFinal) {
              finalTranscript += event.results[i][0].transcript;
            } else {
              interimTranscript += event.results[i][0].transcript;
            }
          }

          const activeText = (finalTranscript || interimTranscript).trim();
          if (activeText) {
            onEmit(activeText, !!finalTranscript);
            this.currentCaption.set({ speaker: displayName, text: activeText });
            if (finalTranscript) {
              this.capturedTranscripts.update(list => [...list, `${displayName}: ${finalTranscript.trim()}`]);
            }
          }
        };

        this.speechRecognizer.onerror = (e: any) => {
          console.warn('SpeechRecognition notice:', e);
        };

        this.speechRecognizer.start();
      } catch (e) {
        console.warn('Could not start SpeechRecognition:', e);
      }
    } else {
      this.stop();
    }

    return nextState;
  }

  handleRemoteCaption(speakerName: string, text: string, isFinal: boolean): void {
    this.currentCaption.set({ speaker: speakerName, text });
    if (isFinal) {
      this.capturedTranscripts.update(list => [...list, `${speakerName}: ${text}`]);
    }
    this.translateCurrentCaption(speakerName, text, this.captionLanguage());
  }

  setCaptionLanguage(lang: string): void {
    this.captionLanguage.set(lang);
    const current = this.currentCaption();
    if (current) {
      this.translateCurrentCaption(current.speaker, current.text, lang);
    }
  }

  stop(): void {
    if (this.speechRecognizer) {
      try {
        this.speechRecognizer.stop();
      } catch { /* ignore */ }
      this.speechRecognizer = null;
    }
    this.isCaptionsEnabled.set(false);
    this.currentCaption.set(null);
    this.translatedCaption.set(null);
  }

  private translateCurrentCaption(speaker: string, text: string, targetLang: string): void {
    if (targetLang === 'en' || !text) {
      this.translatedCaption.set(null);
      return;
    }
    const translated = this.translateText(text, targetLang);
    this.translatedCaption.set({ speaker, text: translated, lang: targetLang });
  }

  translateText(text: string, targetLang: string): string {
    const dict: Record<string, Record<string, string>> = {
      es: {
        hello: 'hola',
        hi: 'hola',
        'good morning': 'buenos días',
        'good afternoon': 'buenas tardes',
        'thank you': 'gracias',
        thanks: 'gracias',
        yes: 'sí',
        no: 'no',
        'can you hear me': '¿puedes escucharme?',
        'i agree': 'estoy de acuerdo',
        question: 'pregunta',
        meeting: 'reunión',
        project: 'proyecto',
        screen: 'pantalla',
        presentation: 'presentación',
        'next slide': 'siguiente diapositiva',
        'action item': 'tarea pendiente',
        goodbye: 'adiós'
      },
      fr: {
        hello: 'bonjour',
        hi: 'salut',
        'good morning': 'bonjour',
        'good afternoon': 'bon après-midi',
        'thank you': 'merci',
        thanks: 'merci',
        yes: 'oui',
        no: 'non',
        'can you hear me': 'm’entendez-vous ?',
        'i agree': 'je suis d’accord',
        question: 'question',
        meeting: 'réunion',
        project: 'projet',
        screen: 'écran',
        presentation: 'présentation',
        'next slide': 'diapositive suivante',
        'action item': 'point d’action',
        goodbye: 'au revoir'
      },
      de: {
        hello: 'hallo',
        hi: 'hallo',
        'good morning': 'guten morgen',
        'good afternoon': 'guten tag',
        'thank you': 'danke',
        thanks: 'danke',
        yes: 'ja',
        no: 'nein',
        'can you hear me': 'kannst du mich hören?',
        'i agree': 'ich stimme zu',
        question: 'frage',
        meeting: 'besprechung',
        project: 'projekt',
        screen: 'bildschirm',
        presentation: 'präsentation',
        'next slide': 'nächste folie',
        'action item': 'handlungspunkt',
        goodbye: 'auf wiedersehen'
      },
      ja: {
        hello: 'こんにちは',
        hi: 'やあ',
        'good morning': 'おはようございます',
        'good afternoon': 'こんにちは',
        'thank you': 'ありがとうございます',
        thanks: 'ありがとう',
        yes: 'はい',
        no: 'いいえ',
        'can you hear me': '聞こえますか？',
        'i agree': '同感です',
        question: '質問',
        meeting: 'ミーティング',
        project: 'プロジェクト',
        screen: '画面',
        presentation: 'プレゼンテーション',
        'next slide': '次のスライド',
        'action item': 'アクションアイテム',
        goodbye: 'さようなら'
      }
    };

    const targetDict = dict[targetLang];
    if (!targetDict) return text;

    let result = text;
    for (const [k, v] of Object.entries(targetDict)) {
      const reg = new RegExp(`\\b${k}\\b`, 'gi');
      result = result.replace(reg, v);
    }
    return result;
  }
}
