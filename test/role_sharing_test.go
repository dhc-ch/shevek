package test

import (
	"fmt"
	"testing"
)

// Who may use an object can't share it, nor take it from others: that takes the
// right to change it, whichever endpoint they ask.
func TestUsersOfAnObjectCannotShareIt(t *testing.T) {
	a := adminClient(t)
	org := newOrg(t, a)
	created := func(res string, body map[string]any) int64 {
		t.Helper()
		body["name"], body["organization"] = uniq(res), org
		return must(t, a.post(res+"/", body), 201).id()
	}
	definition := func(name string) any {
		t.Helper()
		found := must(t, a.get("role_definitions/?name="+name), 200).results()
		if len(found) != 1 {
			t.Fatalf("no role definition %s", name)
		}
		return found[0]["id"]
	}
	workflow, inventory, team := created("workflow_job_templates", map[string]any{}), created("inventories", map[string]any{}), created("teams", map[string]any{})

	for _, on := range []struct {
		res        string
		id         int64
		role       string
		definition string
		admin      string
	}{
		{"workflow_job_templates", workflow, "execute_role", "WorkflowJobTemplate+Execute", "admin_role"},
		{"inventories", inventory, "use_role", "Inventory+Use", "admin_role"},
		{"teams", team, "member_role", "Team+Member", "admin_role"},
		{"organizations", org, "member_role", "Organization+Member", "admin_role"},
	} {
		t.Run(on.res, func(t *testing.T) {
			role, rd := objectRole(t, a, on.res, on.id, on.role), definition(on.definition)
			holder, holderID := newUser(t, a)
			colleague, colleagueID := newUser(t, a)
			stranger, strangerID := newUser(t, a)
			boss, bossID := newUser(t, a)
			for _, id := range []int64{holderID, colleagueID} {
				must(t, a.post(fmt.Sprintf("users/%d/roles/", id), map[string]any{"id": role}), 204)
			}
			must(t, a.post(fmt.Sprintf("users/%d/roles/", bossID), map[string]any{"id": objectRole(t, a, on.res, on.id, on.admin)}), 204)
			path := fmt.Sprintf("%s/%d/", on.res, on.id)
			must(t, holder.get(path), 200)

			refused := func(what string, r resp) {
				t.Helper()
				if r.Status != 400 && r.Status != 403 && r.Status != 404 {
					t.Errorf("%s: %d %s", what, r.Status, r.Raw)
				}
			}
			refused("shares it", holder.post(fmt.Sprintf("users/%d/roles/", strangerID), map[string]any{"id": role}))
			refused("shares it from the role", holder.post(fmt.Sprintf("roles/%d/users/", role), map[string]any{"id": strangerID}))
			refused("shares it with an assignment", holder.post("role_user_assignments/",
				map[string]any{"role_definition": rd, "user": strangerID, "object_id": on.id}))
			refused("takes it from a colleague", holder.post(fmt.Sprintf("roles/%d/users/", role), map[string]any{"id": colleagueID, "disassociate": true}))
			for _, id := range []int64{holderID, colleagueID} {
				assignment := must(t, a.get(fmt.Sprintf("role_user_assignments/?user=%d&role_definition=%v&object_id=%d", id, rd, on.id)), 200).results()[0]["id"]
				refused("deletes an assignment", holder.delete(fmt.Sprintf("role_user_assignments/%v/", assignment)))
			}
			must(t, holder.get(path), 200)
			must(t, colleague.get(path), 200)
			refused("the stranger sees it", stranger.get(path))

			if on.res != "organizations" {
				must(t, boss.post("role_user_assignments/", map[string]any{"role_definition": rd, "user": strangerID, "object_id": on.id}), 201)
				must(t, stranger.get(path), 200)
			}
		})
	}
}
