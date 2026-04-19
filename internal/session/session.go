package session

import (
	"bufio"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	DefaultUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/135.0.0.0 Safari/537.36"
)

var requiredCookieNames = []string{"sessionid", "csrftoken", "ds_user_id"}

type Info struct {
	Path         string   `json:"path"`
	Loaded       int      `json:"loaded"`
	MissingNames []string `json:"missing_names,omitempty"`
}

func LoadJar(path string) (*cookiejar.Jar, Info, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, Info{}, fmt.Errorf("open cookie file: %w", err)
	}
	defer file.Close()

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, Info{}, fmt.Errorf("create cookie jar: %w", err)
	}

	hosts := map[string][]*http.Cookie{}
	seenRequired := map[string]bool{}
	loaded := 0

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "#\t") {
			continue
		}

		httpOnly := false
		if strings.HasPrefix(line, "#HttpOnly_") {
			httpOnly = true
			line = strings.TrimPrefix(line, "#HttpOnly_")
		}
		if strings.HasPrefix(line, "#") {
			continue
		}

		fields := strings.Split(line, "\t")
		if len(fields) != 7 {
			continue
		}

		domain := fields[0]
		pathValue := fields[2]
		secure := strings.EqualFold(fields[3], "TRUE")
		name := fields[5]
		value := sanitizeCookieValue(fields[6])
		if domain == "" || name == "" {
			continue
		}

		host := strings.TrimPrefix(domain, ".")
		scheme := "https"
		if !secure {
			scheme = "http"
		}
		cookie := &http.Cookie{
			Name:     name,
			Value:    value,
			Path:     pathValue,
			Domain:   host,
			Secure:   secure,
			HttpOnly: httpOnly,
		}
		hosts[scheme+"://"+host] = append(hosts[scheme+"://"+host], cookie)
		loaded++
		for _, required := range requiredCookieNames {
			if name == required {
				seenRequired[name] = true
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, Info{}, fmt.Errorf("scan cookie file: %w", err)
	}
	if loaded == 0 {
		return nil, Info{}, errors.New("cookie file is empty or invalid")
	}

	for rawURL, cookies := range hosts {
		parsedURL, err := url.Parse(rawURL)
		if err != nil {
			return nil, Info{}, fmt.Errorf("parse cookie host %q: %w", rawURL, err)
		}
		jar.SetCookies(parsedURL, cookies)
	}

	var missing []string
	for _, required := range requiredCookieNames {
		if !seenRequired[required] {
			missing = append(missing, required)
		}
	}
	info := Info{
		Path:         path,
		Loaded:       loaded,
		MissingNames: missing,
	}
	if len(missing) > 0 {
		return nil, info, fmt.Errorf("cookie file missing required cookies: %s", strings.Join(missing, ", "))
	}
	return jar, info, nil
}

func NewHTTPClient(jar http.CookieJar) *http.Client {
	return &http.Client{
		Jar:     jar,
		Timeout: 45 * time.Second,
	}
}

func sanitizeCookieValue(input string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x21 || r > 0x7e {
			return -1
		}
		switch r {
		case '"', ',', ';', '\\':
			return -1
		default:
			return r
		}
	}, input)
}
