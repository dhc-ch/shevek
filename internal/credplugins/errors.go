package credplugins

import (
	"cmp"
	"net/url"
	"slices"
	"strings"

	"github.com/dhc-ch/shevek/internal/credtypes"
)

const masked = "$encrypted$"

type maskedError struct {
	error
	text string
}

func (e *maskedError) Error() string { return e.text }
func (e *maskedError) Unwrap() error { return e.error }

// hideSecrets masks the credential's secret inputs in err. People who can't
// read the credential see it, in a job's explanation: it can quote the
// request's URL, which has CyberArk's application ID, or the store's answer.
func hideSecrets(err error, namespace string, inputs map[string]any) error {
	var forms []string
	for _, id := range secretInputs(namespace) {
		if v := s(inputs, id); len(v) >= 4 {
			forms = append(forms, v, pyQuote(v), url.QueryEscape(v))
		}
	}
	slices.SortFunc(forms, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	text := err.Error()
	for _, f := range forms {
		text = strings.ReplaceAll(text, f, masked)
	}
	if text == err.Error() {
		return err
	}
	return &maskedError{err, text}
}

func secretInputs(namespace string) []string {
	var ids []string
	for _, d := range credtypes.Managed {
		if d.Namespace != namespace {
			continue
		}
		schema, err := credtypes.Parse(d.Inputs)
		if err != nil {
			continue
		}
		for _, f := range schema.Fields {
			if f.Secret {
				ids = append(ids, f.ID)
			}
		}
	}
	return ids
}
