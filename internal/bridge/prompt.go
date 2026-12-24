package bridge

import (
	"encoding/json"

	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/core/vault"
)

const (
	promptHostKey    = "hostKey"
	promptChangedKey = "changedHostKey"
	promptPassword   = "password"
	promptPassphrase = "passphrase"
)

type Prompt struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"`
	Subject        string `json:"subject"`
	KeyType        string `json:"keyType,omitempty"`
	Fingerprint    string `json:"fingerprint,omitempty"`
	OldFingerprint string `json:"oldFingerprint,omitempty"`
}

type answer struct {
	ID   string `json:"id"`
	OK   bool   `json:"ok"`
	Text string `json:"text"`
}

func (bridge *Bridge) hooks(done func() <-chan struct{}) sshx.Hooks {
	return sshx.Hooks{
		ConfirmHostKey: func(info sshx.HostKeyInfo) bool {
			prompt := Prompt{Kind: promptHostKey, Subject: info.Host, KeyType: info.KeyType, Fingerprint: info.Fingerprint}

			if info.Changed {
				prompt.Kind, prompt.OldFingerprint = promptChangedKey, info.OldFingerprint
			}

			return bridge.ask(prompt, done()).OK
		},
		AskPassword: func(text string) (string, bool) {
			reply := bridge.ask(Prompt{Kind: promptPassword, Subject: text}, done())
			return reply.Text, reply.OK
		},
		KeyPassphrase: func(key vault.Key) (string, bool) {
			reply := bridge.ask(Prompt{Kind: promptPassphrase, Subject: key.Label}, done())
			return reply.Text, reply.OK
		},
	}
}

func (bridge *Bridge) ask(prompt Prompt, done <-chan struct{}) answer {
	prompt.ID = vault.NewID()
	replies := make(chan answer, 1)

	bridge.mu.Lock()
	bridge.prompts[prompt.ID] = replies
	bridge.mu.Unlock()

	defer func() {
		bridge.mu.Lock()
		delete(bridge.prompts, prompt.ID)
		bridge.mu.Unlock()
	}()

	bridge.emit(Event{Type: eventPrompt, Prompt: &prompt})

	select {
	case reply := <-replies:
		return reply
	case <-done:
		return answer{}
	}
}

func (bridge *Bridge) answerPrompt(input json.RawMessage) (any, error) {
	reply, err := decode[answer](input)

	if err != nil {
		return nil, err
	}

	bridge.mu.Lock()
	replies, ok := bridge.prompts[reply.ID]
	delete(bridge.prompts, reply.ID)
	bridge.mu.Unlock()

	if ok {
		replies <- reply
	}

	return nil, nil
}
