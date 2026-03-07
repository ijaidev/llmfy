package rewrite

import (
	"fmt"
	"net/url"
)

type URLRewriter interface {
	Rewrite(u *url.URL) (*url.URL, error)
}

type noopRewriter struct{}

func (n noopRewriter) Rewrite(u *url.URL) (*url.URL, error) {
	v := *u
	return &v, nil
}

type originRewriter struct {
	origin *url.URL
}

func New(origin string) (URLRewriter, error) {
	if origin == "" {
		return noopRewriter{}, nil
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid origin override: %s", origin)
	}
	return originRewriter{origin: u}, nil
}

func (r originRewriter) Rewrite(u *url.URL) (*url.URL, error) {
	if u == nil {
		return nil, fmt.Errorf("nil URL")
	}
	v := *u
	v.Scheme = r.origin.Scheme
	v.Host = r.origin.Host
	v.User = r.origin.User
	return &v, nil
}
