package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"racklore/internal/access"
)

type RuleBody struct {
	RoleID string `json:"roleId" maxLength:"64"`
	Level  string `json:"level" enum:"none,read,edit,manage"`
}

type RulesBody struct {
	Rules []RuleBody `json:"rules" nullable:"false" maxItems:"200" doc:"leer = alles geerbt"`
}

type aclOutput struct {
	Body struct {
		Rules     []RuleBody `json:"rules" nullable:"false" doc:"hier gesetzt"`
		Inherited []RuleBody `json:"inherited" nullable:"false" doc:"gilt für Rollen ohne eigene Regel"`
	}
}

type aclInput struct {
	NodePath
	Body RulesBody
}

type rootACLInput struct{ Body RulesBody }

var levelNames = []string{access.None: "none", access.Read: "read", access.Edit: "edit", access.Manage: "manage"}

func (b RulesBody) toRules() map[string]access.Level {
	out := make(map[string]access.Level, len(b.Rules))
	for _, r := range b.Rules {
		for level, name := range levelNames {
			if name == r.Level {
				out[r.RoleID] = access.Level(level)
			}
		}
	}
	return out
}

func fromRules(rules map[string]access.Level) []RuleBody {
	out := make([]RuleBody, 0, len(rules))
	for role, level := range rules {
		out = append(out, RuleBody{RoleID: role, Level: levelNames[level]})
	}
	return out
}

func (s *Server) registerAccess() {
	tags := []string{"access"}
	personal(s, huma.Operation{OperationID: "get-root-acl", Method: http.MethodGet, Path: "/acl", Tags: tags, Summary: "Grundrechte der Rollen"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*aclOutput, error) {
			rules, err := s.nodes.RootRules(ctx, v)
			out := &aclOutput{}
			out.Body.Rules, out.Body.Inherited = fromRules(rules), []RuleBody{}
			return out, err
		})
	personal(s, huma.Operation{OperationID: "set-root-acl", Method: http.MethodPut, Path: "/acl", Tags: tags, Summary: "Grundrechte ersetzen",
		DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, v access.Viewer, in *rootACLInput) (*struct{}, error) {
			return nil, s.nodes.SetRootRules(ctx, v, in.Body.toRules())
		})
	personal(s, huma.Operation{OperationID: "get-node-acl", Method: http.MethodGet, Path: "/nodes/{id}/acl", Tags: tags,
		Summary: "Rechte an Ordner oder Eintrag", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*aclOutput, error) {
			own, inherited, err := s.nodes.Rules(ctx, v, in.ID)
			out := &aclOutput{}
			out.Body.Rules, out.Body.Inherited = fromRules(own), fromRules(inherited)
			return out, err
		})
	personal(s, huma.Operation{OperationID: "set-node-acl", Method: http.MethodPut, Path: "/nodes/{id}/acl", Tags: tags,
		Summary: "Eigene Regeln ersetzen", DefaultStatus: http.StatusNoContent, Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *aclInput) (*struct{}, error) {
			return nil, s.nodes.SetRules(ctx, v, in.ID, in.Body.toRules())
		})
}
