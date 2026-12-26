package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const minVisitorSecretLength = 32

type Web struct {
	PublicURL     string
	VisitorSecret Secret
}

func loadWeb() (Web, error) {
	visitorSecret := strings.TrimSpace(os.Getenv("VISITOR_ADDRESS_SECRET"))
	if visitorSecret != "" && len(visitorSecret) < minVisitorSecretLength {
		return Web{}, fmt.Errorf("VISITOR_ADDRESS_SECRET: must be at least %d characters", minVisitorSecretLength)
	}
	publicURL, err := loadPublicWebURL()
	if err != nil {
		return Web{}, err
	}
	return Web{PublicURL: publicURL, VisitorSecret: NewSecret(visitorSecret)}, nil
}

func loadPublicWebURL() (string, error) {
	raw := strings.TrimSpace(os.Getenv("PUBLIC_WEB_URL"))
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	switch {
	case err != nil:
	case u.Scheme != "http" && u.Scheme != "https":
		err = errors.New("must be an http or https URL")
	case u.Host == "":
		err = errors.New("must have a host")
	case !validPort(u.Port()):
		err = errors.New("port must be between 1 and 65535")
	case u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "":
		err = errors.New("must not have user info, a query or a fragment")
	}
	if err != nil {
		return "", fmt.Errorf("PUBLIC_WEB_URL: %w", err)
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func validPort(port string) bool {
	if port == "" {
		return true
	}
	n, err := strconv.Atoi(port)
	return err == nil && n >= 1 && n <= 65535
}
