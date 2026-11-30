package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"time"
)

// codemagicTarget pushes variables into a Codemagic variable group via the
// REST API (https://api.codemagic.io, x-auth-token header). Values are sent
// only in request bodies; response bodies are never printed because they
// could echo variable values.
type codemagicTarget struct {
	apiURL string
	appID  string
	group  string
	token  string
	secure bool
	client *http.Client
}

func newCodemagicTarget(apiURL, appID, group, token string, secure bool) *codemagicTarget {
	return &codemagicTarget{
		apiURL: apiURL,
		appID:  appID,
		group:  group,
		token:  token,
		secure: secure,
		client: &http.Client{Timeout: 30 * time.Second},
	}
}

type codemagicGroup struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (c *codemagicTarget) Sync(vars map[string]string) error {
	groupID, err := c.ensureGroup()
	if err != nil {
		return err
	}
	return c.importVariables(groupID, vars)
}

// ensureGroup returns the ID of the variable group, creating it under the
// app when it does not exist yet.
func (c *codemagicTarget) ensureGroup() (string, error) {
	var groups []codemagicGroup
	if err := c.doJSON(http.MethodGet,
		fmt.Sprintf("/api/v3/apps/%s/variable-groups", c.appID),
		nil, &groups); err != nil {
		return "", fmt.Errorf("listing variable groups: %w", err)
	}

	for _, g := range groups {
		if g.Name == c.group {
			return g.ID, nil
		}
	}

	var created codemagicGroup
	if err := c.doJSON(http.MethodPost,
		fmt.Sprintf("/api/v3/apps/%s/variable-groups", c.appID),
		map[string]string{"name": c.group}, &created); err != nil {
		return "", fmt.Errorf("creating variable group %q: %w", c.group, err)
	}
	return created.ID, nil
}

// importVariables bulk-imports the variables into the group in a single
// request. Names are sorted for a deterministic payload.
func (c *codemagicTarget) importVariables(groupID string, vars map[string]string) error {
	names := make([]string, 0, len(vars))
	for name := range vars {
		names = append(names, name)
	}
	sort.Strings(names)

	type variable struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	variables := make([]variable, 0, len(vars))
	for _, name := range names {
		variables = append(variables, variable{Name: name, Value: vars[name]})
	}

	payload := struct {
		Secure    bool       `json:"secure"`
		Variables []variable `json:"variables"`
	}{Secure: c.secure, Variables: variables}

	return c.doJSON(http.MethodPost,
		fmt.Sprintf("/api/v3/variable-groups/%s/variables", groupID),
		&payload, nil)
}

// doJSON performs one API request. Response bodies are decoded into out
// when non-nil but error messages carry only the status code — never the
// body, which could echo a variable value.
func (c *codemagicTarget) doJSON(method, path string, body interface{}, out interface{}) error {
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(buf)
	}

	req, err := http.NewRequest(method, c.apiURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("x-auth-token", c.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("%s %s returned status %d (check the API token, app id, and group)", method, path, resp.StatusCode)
	}

	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return fmt.Errorf("decoding response of %s %s: %w", method, path, err)
		}
	}
	return nil
}
