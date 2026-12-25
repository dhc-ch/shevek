package mcpserver

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

// afterCreate says, in a create tool's description, which tools finish what
// it starts.
var afterCreate = map[string]string{
	"job_template":               "Then attach its credentials, instance groups, labels and notifications with attach_to_template, and give it a survey with set_survey.",
	"workflow_job_template":      "Then add its steps with create_workflow_job_template_node, order them with link_workflow_nodes, attach labels and notifications with attach_to_template, and give it a survey with set_survey.",
	"workflow_job_template_node": "A node without a parent runs first: link it to the others with link_workflow_nodes.",
	"label":                      "Then put it on a template with attach_to_template.",
	"notification_template":      "Then attach it to a template with attach_to_template.",
	"credential":                 "Then attach it to a job template with attach_to_template.",
	"instance_group":             "Then attach it to a job template with attach_to_template.",
}

var (
	notifyEvents = []string{"started", "success", "error", "approvals", "first_error", "recovered", "slow"}
	attachable   = []string{"credential", "instance_group", "label", "notification_template"}
	nodeOutcomes = []string{"success", "failure", "always"}
)

// attachList is the template's sublist that holds the objects of a kind.
func attachList(res string, args map[string]any) (string, error) {
	kind, event := strArg(args, "kind"), strArg(args, "event")
	if event != "" && kind != "notification_template" {
		return "", errors.New("event goes with a notification_template only.")
	}
	switch kind {
	case "credential", "instance_group":
		if res != "job_templates" {
			return "", fmt.Errorf("A workflow has no %ss: attach them to the job templates it runs.", strings.ReplaceAll(kind, "_", " "))
		}
		return kind + "s", nil
	case "label":
		return "labels", nil
	case "notification_template":
		for _, e := range notifyEvents {
			if e == event && (e != "approvals" || res == "workflow_job_templates") {
				return "notification_templates_" + e, nil
			}
		}
		return "", fmt.Errorf("event is one of %s; approvals is for workflows.", strings.Join(notifyEvents, ", "))
	}
	return "", fmt.Errorf("kind is one of %s.", strings.Join(attachable, ", "))
}

func attachTool(detach bool) *tool {
	name, title := "attach_to_template", "Attach to a template"
	desc := "Attach a credential, an instance group, a label or a notification template to a job template, or a label or a notification template to a workflow. A job template takes one credential of each type, and one vault credential of each vault id. Returns what the template then has of that kind."
	if detach {
		name, title = "detach_from_template", "Detach from a template"
		desc = "Take a credential, an instance group, a label or a notification template off a template. The object itself is kept. Returns what the template still has of that kind."
	}
	return writeTool(name, title, desc, changes("", detach, true),
		object([]string{"template_type", "id", "kind", "object_id"},
			prop{"template_type", enum("job_template or workflow_job_template.", "job_template", "workflow_job_template")},
			prop{"id", integer("The template's id.")},
			prop{"kind", enum("What object_id is.", attachable...)},
			prop{"object_id", integer("The id of the credential, instance group, label or notification template.")},
			prop{"event", enum("For a notification template: when it is sent. approvals is for workflows; first_error, recovered and slow compare a run with the ones before.", notifyEvents...)},
		),
		func(c *call, args map[string]any) (any, error) {
			res, id, err := templateArgs(args)
			if err != nil {
				return nil, err
			}
			oid, err := idArg(args, "object_id")
			if err != nil {
				return nil, err
			}
			list, err := attachList(res, args)
			if err != nil {
				return nil, err
			}
			return c.link(fmt.Sprintf("%s/%d/%s/", res, id, list), oid, detach)
		})
}

func nodeLinkTool(unlink bool) *tool {
	name, title := "link_workflow_nodes", "Link workflow nodes"
	desc := "Make a workflow's node run after another one: when it succeeds, when it fails, or always. Two nodes have one link at most, and links make no cycle. Returns the nodes that follow from_node with that outcome."
	if unlink {
		name, title = "unlink_workflow_nodes", "Unlink workflow nodes"
		desc = "Remove a link between two nodes of a workflow. A node left without a parent runs first. Returns the nodes that still follow from_node with that outcome."
	}
	return writeTool(name, title, desc, changes("", unlink, unlink),
		object([]string{"from_node", "to_node", "outcome"},
			prop{"from_node", integer("The id of the workflow_job_template_node that runs before.")},
			prop{"to_node", integer("The id of the workflow_job_template_node that runs after.")},
			prop{"outcome", enum("What from_node must do for to_node to run.", nodeOutcomes...)},
		),
		func(c *call, args map[string]any) (any, error) {
			from, err := idArg(args, "from_node")
			if err != nil {
				return nil, err
			}
			to, err := idArg(args, "to_node")
			if err != nil {
				return nil, err
			}
			for _, o := range nodeOutcomes {
				if strArg(args, "outcome") == o {
					return c.link(fmt.Sprintf("workflow_job_template_nodes/%d/%s_nodes/", from, o), to, unlink)
				}
			}
			return nil, fmt.Errorf("outcome is one of %s.", strings.Join(nodeOutcomes, ", "))
		})
}

// link attaches an object to a sublist, or detaches it, and returns the ids
// and names of what the sublist then holds.
func (c *call) link(path string, id int64, remove bool) (any, error) {
	body := map[string]any{"id": id}
	if remove {
		body["disassociate"] = true
	}
	if _, err := c.do("POST", path, nil, body); err != nil {
		return nil, err
	}
	objs, n, err := c.list(path, url.Values{"page_size": {"200"}})
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, o := range objs {
		e := map[string]any{"id": o["id"]}
		for _, k := range []string{"name", "identifier"} {
			if o[k] != nil {
				e[k] = o[k]
			}
		}
		out = append(out, e)
	}
	return map[string]any{"count": n, "results": out}, nil
}

func surveyTools() []*tool {
	template := []prop{
		{"template_type", enum("job_template or workflow_job_template.", "job_template", "workflow_job_template")},
		{"id", integer("The template's id.")},
	}
	question := object([]string{"question_name", "variable", "type", "required"},
		prop{"question_name", str("The question, as the person who launches reads it.")},
		prop{"question_description", str("A hint under it.")},
		prop{"variable", str("The extra variable that gets the answer.")},
		prop{"type", enum("The answer's type.", "text", "textarea", "password", "integer", "float", "multiplechoice", "multiselect")},
		prop{"required", boolean("Whether an answer is needed.")},
		prop{"default", anyValue("The default answer. For a password, $encrypted$ keeps the one stored.")},
		prop{"choices", &jsonschema.Schema{Type: "array", Items: str("A choice."), Description: "The choices of a multiplechoice or multiselect question."}},
		prop{"min", integer("The least length, or the least number.")},
		prop{"max", integer("The most length, or the greatest number.")},
	)
	question.Description = "Other keys that get_survey returns, such as show_if and choices_from, are kept when given back."
	return []*tool{
		readTool("get_survey", "Read a survey", "A template's survey: whether launches ask it, and its questions. Password defaults come back $encrypted$.",
			object([]string{"template_type", "id"}, template...),
			func(c *call, args map[string]any) (any, error) {
				res, id, err := templateArgs(args)
				if err != nil {
					return nil, err
				}
				return c.survey(res, id)
			}),
		writeTool("set_survey", "Write a survey", "Replace a template's survey with these questions, in this order, and have launches ask it. To change one question, call get_survey first, and give every question back. An empty list removes the survey.",
			changes("", true, true), object([]string{"template_type", "id", "questions"}, append(template,
				prop{"questions", &jsonschema.Schema{Type: "array", Items: question, Description: "Every question of the survey."}},
				prop{"enabled", boolean("Whether launches ask the survey: true by default.")})...),
			func(c *call, args map[string]any) (any, error) {
				res, id, err := templateArgs(args)
				if err != nil {
					return nil, err
				}
				questions, ok := args["questions"].([]any)
				if !ok {
					return nil, errors.New("questions is a list of questions; an empty one removes the survey.")
				}
				enabled, ok := args["enabled"].(bool)
				if !ok {
					enabled = true
				}
				path := fmt.Sprintf("%s/%d/", res, id)
				if len(questions) == 0 {
					enabled = false
					_, err = c.do("DELETE", path+"survey_spec/", nil, nil)
				} else {
					var old map[string]any
					if old, err = c.getObj(path+"survey_spec/", nil); err != nil {
						return nil, err
					}
					_, err = c.do("POST", path+"survey_spec/", nil, map[string]any{"name": strArg(old, "name"), "description": strArg(old, "description"), "spec": questions})
				}
				if err != nil {
					return nil, err
				}
				if _, err := c.do("PATCH", path, nil, map[string]any{"survey_enabled": enabled}); err != nil {
					return nil, fmt.Errorf("The questions are saved, but survey_enabled isn't: %w", err)
				}
				return c.survey(res, id)
			}),
	}
}

func (c *call) survey(res string, id int64) (any, error) {
	t, err := c.getObj(fmt.Sprintf("%s/%d/", res, id), nil)
	if err != nil {
		return nil, err
	}
	spec, err := c.getObj(fmt.Sprintf("%s/%d/survey_spec/", res, id), nil)
	if err != nil {
		return nil, err
	}
	questions := anyList(spec["spec"])
	if questions == nil {
		questions = []any{}
	}
	return map[string]any{"enabled": t["survey_enabled"], "questions": questions}, nil
}
