package test

import (
	"fmt"
	"strings"
	"testing"
)

// The launch form sends a template's own variables back with the ones someone
// typed, and a relaunch replays both: those left as they are stay the
// template's.
func TestLaunchRepeatsTemplateVars(t *testing.T) {
	requireAnsible(t)
	f := newRepoFixture(t, map[string]string{"say.yml": `- hosts: all
  gather_facts: false
  tasks:
    - ansible.builtin.debug:
        msg: "own={{ own }} typed={{ typed | default('') }} timeout={{ ansible_command_timeout }}"
      run_once: true
`})
	a := f.a
	jt := f.template(t, "say.yml", map[string]any{"ask_variables_on_launch": true, "extra_vars": "own: \"{{ 'temp' ~ 'late' }}\"\nansible_command_timeout: 41\n"})

	launched := f.launch(t, a, jt, map[string]any{"extra_vars": map[string]any{
		"own": "{{ 'temp' ~ 'late' }}", "ansible_command_timeout": 41, "typed": "{{ 1 + 1 }}"}})
	mustStatus(t, f, launched, "successful")
	again := waitJob(t, a, fmt.Sprintf("jobs/%d/", must(t, a.post(fmt.Sprintf("jobs/%d/relaunch/", launched.id()), map[string]any{}), 201).id()))
	mustStatus(t, f, again, "successful")
	for name, id := range map[string]int64{"launch": launched.id(), "relaunch": again.id()} {
		if out := f.stdout(t, id); !strings.Contains(out, "own=template typed={{ 1 + 1 }} timeout=41") {
			t.Errorf("%s:\n%s", name, out)
		}
	}

	r := must(t, a.post(fmt.Sprintf("job_templates/%d/launch/", jt), map[string]any{"extra_vars": map[string]any{"ansible_command_timeout": 42}}), 400)
	if !strings.Contains(fmt.Sprint(r.Body["extra_vars"]), "cannot be set at launch") {
		t.Errorf("a changed ansible_ variable: %v", r.Body)
	}
}
