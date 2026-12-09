package present

import "testing"

func TestTextLang(t *testing.T) {
	for text, want := range map[string]string{
		"climenole: Approve the signature in 1Password": "en",
		"climenole: 1Password で署名を承認する":                 "ja",
		"カタカナ":  "ja",
		"漢字":    "ja",
		"123 !": "",
	} {
		if got := textLang(text); got != want {
			t.Errorf("textLang(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestVoiceFor(t *testing.T) {
	list := `Bells               en_US    # Hello! My name is Bells.
Eddy (英語（アメリカ）)     en_US    # Hello! My name is Eddy.
Kyoko (日本語（日本）)     ja_JP    # こんにちは! 私の名前はKyokoです。
Samantha            en_US    # Hello! My name is Samantha.
`
	for lang, want := range map[string]string{"en": "Samantha", "ja": "Kyoko", "fr": ""} {
		if got := voiceFor(list, lang); got != want {
			t.Errorf("voiceFor(%q) = %q, want %q", lang, got, want)
		}
	}
	if got := voiceFor("Bells               en_US    # Hello!\n", "en"); got != "" {
		t.Errorf("voiceFor = %q, want none of the novelty voices", got)
	}
}

func TestLangOf(t *testing.T) {
	for in, want := range map[string]string{"ja-JP": "ja", "en_US.UTF-8": "en", "en": "en", "": ""} {
		if got := langOf(in); got != want {
			t.Errorf("langOf(%q) = %q, want %q", in, got, want)
		}
	}
}
