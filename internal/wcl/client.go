// Package wcl imports public Warcraft Logs encounters into the local combat model.
package wcl

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"rotationtutor/internal/effects"
)

type Client struct {
	durations   effects.Durations
	http        *http.Client
	credentials func() (credentials, error)
}

type credentials struct {
	ID     string `json:"client_id"`
	Secret string `json:"client_secret"`
}

func NewClient(d effects.Durations) *Client {
	return &Client{durations: d, http: &http.Client{Timeout: 40 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, credentials: loadCredentials}
}

func loadCredentials() (credentials, error) {
	c := credentials{os.Getenv("WCL_CLIENT_ID"), os.Getenv("WCL_CLIENT_SECRET")}
	if c.ID == "" && c.Secret == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return c, err
		}
		data, err := os.ReadFile(filepath.Join(home, ".config", "rotationtutor", "wcl.json"))
		if err == nil && json.Unmarshal(data, &c) != nil {
			return c, errors.New("invalid JSON in ~/.config/rotationtutor/wcl.json")
		}
	}
	if c.ID == "" || c.Secret == "" {
		return c, errors.New("Set client_id and client_secret in ~/.config/rotationtutor/wcl.json, then retry Import.")
	}
	return c, nil
}

type selection struct {
	code          string
	fight, source int
}

var reportPath = regexp.MustCompile(`^/reports/([a-zA-Z0-9]{16})/?$`)

func parseLink(raw string) (selection, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Host != "forever.warcraftlogs.com" && u.Host != "www.warcraftlogs.com" && u.Host != "warcraftlogs.com") {
		return selection{}, errors.New("paste a Warcraft Logs Forever report URL")
	}
	m := reportPath.FindStringSubmatch(u.Path)
	if m == nil {
		return selection{}, errors.New("invalid Warcraft Logs report code")
	}
	q := u.Query()
	if !q.Has("fight") {
		q, _ = url.ParseQuery(u.Fragment)
	}
	fight, err := strconv.Atoi(q.Get("fight"))
	if err != nil || fight < 1 {
		return selection{}, errors.New("select a single numbered fight on Warcraft Logs and copy its URL")
	}
	source, _ := strconv.Atoi(q.Get("source"))
	return selection{m[1], fight, source}, nil
}

const endpoint = "https://www.warcraftlogs.com"

func (c *Client) send(req *http.Request, dest any) error {
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("Warcraft Logs request failed: %w", err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 429:
		return errors.New("Warcraft Logs API limit reached. Retry later.")
	case 400, 401, 403:
		if req.URL.Path == "/oauth/token" {
			return errors.New("Warcraft Logs rejected the API credentials. Check the client ID and secret.")
		}
		return errors.New("Warcraft Logs denied access. Check report visibility and API access.")
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("Warcraft Logs %s returned HTTP %d", req.URL.Path, res.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(dest); err != nil {
		return fmt.Errorf("invalid Warcraft Logs response: %w", err)
	}
	return nil
}

func (c *Client) token(ctx context.Context) (string, error) {
	cred, err := c.credentials()
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint+"/oauth/token", strings.NewReader("grant_type=client_credentials"))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(cred.ID, cred.Secret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var auth struct {
		Token string `json:"access_token"`
	}
	if err := c.send(req, &auth); err != nil {
		return "", err
	}
	if auth.Token == "" {
		return "", errors.New("Warcraft Logs did not issue an access token")
	}
	return auth.Token, nil
}

const metadata = `query Encounter($code:String!, $fight:Int!){
 reportData {report(code:$code){
  startTime
  fights(fightIDs:[$fight]){id name startTime endTime kill friendlyPlayers enemyNPCs{id}}
  masterData {actors{id gameID name type subType} abilities{gameID name}}
 }}
}`
const page = `query Events($code:String!, $fight:Int!, $start:Float!, $end:Float!){
 reportData {report(code:$code){
  events(fightIDs:[$fight],startTime:$start,endTime:$end,limit:10000,includeResources:true,useAbilityIDs:true){
   data nextPageTimestamp
  }
 }}
}`

func (c *Client) query(ctx context.Context, token, query string, vars map[string]any) (*report, error) {
	body, err := json.Marshal(map[string]any{"query": query, "variables": vars})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint+"/api/v2/client", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	var result struct {
		Errors []struct{ Message string }
		Data   struct{ ReportData struct{ Report *report } }
	}
	if err := c.send(req, &result); err != nil {
		return nil, err
	}
	if len(result.Errors) > 0 {
		return nil, fmt.Errorf("Warcraft Logs: %.300s", result.Errors[0].Message)
	}
	r := result.Data.ReportData.Report
	if r == nil {
		return nil, errors.New("report unavailable. Check the code and public visibility.")
	}
	return r, nil
}

func (c *Client) Import(ctx context.Context, raw string) (*Import, error) {
	link, err := parseLink(raw)
	if err != nil {
		return nil, err
	}
	token, err := c.token(ctx)
	if err != nil {
		return nil, err
	}
	vars := map[string]any{"code": link.code, "fight": link.fight}
	data, err := c.query(ctx, token, metadata, vars)
	if err != nil {
		return nil, err
	}
	if len(data.Fights) != 1 || data.Fights[0].ID != link.fight {
		return nil, errors.New("fight missing from this report")
	}
	fight := data.Fights[0]
	if fight.EndTime-fight.StartTime < 1000 || fight.EndTime-fight.StartTime > 3600000 {
		return nil, errors.New("select a fight between 1 second and 1 hour")
	}
	builder, err := newBuilder(data, link)
	if err != nil {
		return nil, err
	}
	start := fight.StartTime
	vars["end"] = fight.EndTime
	for n := 0; n < 100; n++ {
		vars["start"] = start
		response, err := c.query(ctx, token, page, vars)
		if err != nil {
			return nil, err
		}
		if response.Events == nil {
			return nil, errors.New("Warcraft Logs returned no event page")
		}
		for _, e := range response.Events.Data {
			builder.add(e)
		}
		next := response.Events.NextPageTimestamp
		if next == nil || *next > fight.EndTime {
			c.loadBuffs(ctx, token, link.code, builder)
			return builder.finish()
		}
		if *next <= start {
			return nil, errors.New("Warcraft Logs pagination stalled")
		}
		start = *next
	}
	return nil, errors.New("fight exceeded the 100-page import limit")
}
