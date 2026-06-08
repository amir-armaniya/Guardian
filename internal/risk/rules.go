package risk

import (
	"net"
	"net/url"
	"strings"
)

// Decision is the result of risk evaluation.
type Decision struct {
	Allow            bool
	RequireSnapshot  bool
	Reason           string
	MatchedRuleName  string
}

// Request is a simplified proxy request descriptor.
type Request struct {
	Method  string
	URL     string
	Headers map[string]string
}

// Rule represents a single risk rule.
type Rule struct {
	Name   string
	Match  func(Request) bool
	Action func(Request) Decision
}

// DefaultRules returns the built-in MVP rules.
func DefaultRules() []Rule {
	return []Rule{
		{
			Name: "deny-file-unix-schemes",
			Match: func(r Request) bool {
				u, err := url.Parse(r.URL)
				if err != nil {
					return false
				}
				s := strings.ToLower(u.Scheme)
				return s == "file" || s == "unix"
			},
			Action: func(r Request) Decision {
				return deny("Local file/unix scheme not allowed")
			},
		},
		{
			Name: "deny-localhost",
			Match: func(r Request) bool {
				host := hostOf(r.URL)
				if host == "" {
					return false
				}
				host = strings.ToLower(host)
				return host == "localhost" || host == "127.0.0.1" || host == "::1"
			},
			Action: func(r Request) Decision {
				return deny("localhost access not allowed")
			},
		},
		{
			Name: "deny-private-networks",
			Match: func(r Request) bool {
				host := hostOf(r.URL)
				if host == "" {
					return false
				}
				ip := net.ParseIP(host)
				if ip == nil {
					return false
				}
				return isPrivateIP(ip) && !isAllowListed(host)
			},
			Action: func(r Request) Decision {
				return deny("private network access not allowed")
			},
		},
		{
			Name: "snapshot-on-write-methods",
			Match: func(r Request) bool {
				m := strings.ToUpper(strings.TrimSpace(r.Method))
				return m != "GET" && m != "HEAD"
			},
			Action: func(r Request) Decision {
				return Decision{
					Allow:           true,
					RequireSnapshot: true,
					Reason:          "non-read-only method",
				}
			},
		},
	}
}

// EvaluatorAdapter wraps a slice of Rules and implements Evaluator.
type EvaluatorAdapter struct {
	Rules []Rule
}

func (e *EvaluatorAdapter) Evaluate(req Request) Decision {
	return Evaluate(req, e.Rules)
}

// Evaluate applies rules in order. First match wins.
// If no rules match, default is Allow without snapshot.
func Evaluate(r Request, rules []Rule) Decision {
	for _, rule := range rules {
		if rule.Match != nil && rule.Match(r) {
			if rule.Action != nil {
				d := rule.Action(r)
				d.MatchedRuleName = rule.Name
				return d
			}
		}
	}
	return Decision{Allow: true, RequireSnapshot: false, Reason: "no rule matched"}
}

// --- helpers ---

func deny(reason string) Decision {
	return Decision{Allow: false, RequireSnapshot: false, Reason: reason}
}

func hostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return ""
	}
	host := u.Host
	h, _, err := net.SplitHostPort(host)
	if err == nil {
		return h
	}
	host = strings.TrimPrefix(host, "[")
	host = strings.TrimSuffix(host, "]")
	return host
}

var allowList = map[string]struct{}{}

func isAllowListed(host string) bool {
	_, ok := allowList[host]
	return ok
}

var privateNets []*net.IPNet

func init() {
	cidrs := []string{
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"127.0.0.0/8",
		"::1/128",
		"fc00::/7",
	}
	for _, cidr := range cidrs {
		_, n, err := net.ParseCIDR(cidr)
		if err != nil {
			panic("invalid CIDR: " + cidr)
		}
		privateNets = append(privateNets, n)
	}
}

func isPrivateIP(ip net.IP) bool {
	for _, n := range privateNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
