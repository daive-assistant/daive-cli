package install

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// question is what a plugin asks before it can work, as `daive setup questions` says it.
type question struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Label       string `json:"label"`
	Help        string `json:"help"`
	Placeholder string `json:"placeholder"`
	// Where a secret is sent: an address, or the question whose answer is one.
	To         string `json:"to"`
	ToAnswerOf string `json:"toAnswerOf"`
}

type pluginQuestions struct {
	Plugin    string     `json:"plugin"`
	Name      string     `json:"name"`
	Questions []question `json:"questions"`
}

// bridgeType is a place the vault can read secrets from, as `daive setup secrets` says it.
type bridgeType struct {
	Type   string `json:"type"`
	Label  string `json:"label"`
	Fields []struct {
		Name    string `json:"name"`
		Label   string `json:"label"`
		Help    string `json:"help"`
		Default string `json:"default"`
		Secret  bool   `json:"secret"`
	} `json:"fields"`
	Reference struct {
		Label string `json:"label"`
		Help  string `json:"help"`
	} `json:"reference"`
}

// refused is a gesture the vault did not do, with the sentence that says why: it can be done again.
type refused struct{ why string }

func (r refused) Error() string { return r.why }

// questionsOf asks the project's own command what its plugins need.
func questionsOf(command, folder string) ([]pluginQuestions, error) {
	asking := exec.Command(command, "setup", "questions", "--project", folder)
	var wrong bytes.Buffer
	asking.Stderr = &wrong
	said, err := asking.Output()
	if err != nil {
		return nil, fmt.Errorf("%w\n%s", err, firstLine(wrong.String()))
	}
	var answer struct {
		Plugins []pluginQuestions `json:"plugins"`
	}
	return answer.Plugins, json.Unmarshal(said, &answer)
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return line
}

// vault is the keeper of the project being made: a process that holds what I type, told over its
// standard input, never by an argument nor the environment, which other programs can read.
type vault struct {
	process *exec.Cmd
	orders  io.WriteCloser
	answers *json.Decoder
	bridges []bridgeType
}

func openVault(command, folder string) (*vault, error) {
	process := exec.Command(command, "setup", "secrets", "--project", folder)
	process.Stderr = os.Stderr
	orders, err := process.StdinPipe()
	if err != nil {
		return nil, err
	}
	answers, err := process.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := process.Start(); err != nil {
		return nil, err
	}
	opened := &vault{process: process, orders: orders, answers: json.NewDecoder(answers)}
	var first struct {
		Vault   string       `json:"vault"`
		Bridges []bridgeType `json:"bridges"`
	}
	err = opened.answers.Decode(&first)
	if err == nil && first.Vault != "new" {
		err = errors.New("the project has a vault already")
	}
	if err != nil {
		opened.close()
		return nil, err
	}
	opened.bridges = first.Bridges
	return opened, nil
}

func (v *vault) close() {
	_ = v.orders.Close()
	_ = v.process.Wait()
}

func (v *vault) do(gesture map[string]any) (id string, err error) {
	if err := json.NewEncoder(v.orders).Encode(gesture); err != nil {
		return "", errors.New("the vault stopped")
	}
	var answer struct {
		OK  bool   `json:"ok"`
		Why string `json:"why"`
		ID  string `json:"id"`
	}
	if err := v.answers.Decode(&answer); err != nil {
		return "", errors.New("the vault stopped")
	}
	if !answer.OK {
		return "", refused{answer.Why}
	}
	return answer.ID, nil
}

func (v *vault) create(phrase string) error {
	_, err := v.do(map[string]any{"do": "create", "phrase": phrase})
	return err
}

func (v *vault) addBridge(kind, label string, fields map[string]string) (string, error) {
	return v.do(map[string]any{"do": "bridge", "type": kind, "label": label, "fields": fields})
}

// source is where a secret comes from: what I typed, or what a bridge finds by a reference.
type source struct{ value, bridge, reference string }

func (v *vault) keep(plugin, name, to string, from source) error {
	gesture := map[string]any{"do": "secret", "owner": plugin, "name": name, "to": to, "value": nil, "from": nil}
	if from.bridge == "" {
		gesture["value"] = from.value
	} else {
		gesture["from"] = map[string]string{"bridge": from.bridge, "reference": from.reference}
	}
	_, err := v.do(gesture)
	return err
}
