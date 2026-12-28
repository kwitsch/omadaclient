// Package httpclient sends requests to the controller and decodes its answers.
package httpclient

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"

	"github.com/kwitsch/omadaclient/log"
	"github.com/kwitsch/omadaclient/utils"
)

// timeout limits one request. Without it a controller that stops answering blocks the caller forever.
const timeout = 30 * time.Second

// HttpClient sends requests to one controller and keeps its cookies.
type HttpClient struct {
	http *http.Client
	url  string
	l    *log.Log
}

// NewClient returns a client for the controller at url. With skipVerify it accepts any TLS certificate.
func NewClient(url string, skipVerify, verbose bool) (*HttpClient, error) {
	l := log.New("HttpClient", verbose)
	options := cookiejar.Options{
		PublicSuffixList: publicsuffix.List,
	}

	cookies, err := cookiejar.New(&options)
	if err != nil {
		return nil, err
	}

	httpc := http.Client{
		Jar:     cookies,
		Timeout: timeout,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				//nolint:gosec // opt-in of the caller: controllers usually have a self-signed certificate
				InsecureSkipVerify: skipVerify,
			},
		},
	}

	result := HttpClient{
		http: &httpc,
		url:  url,
		l:    l,
	}

	return &result, nil
}

// Get sends a GET request and returns the body of the response, whatever its status is.
func (c *HttpClient) Get(path, body string, headers, params map[string]string) (*[]byte, error) {
	return c.request(http.MethodGet, path, body, headers, params)
}

// GetD sends a GET request and decodes the result into result, a pointer.
func (c *HttpClient) GetD(path, body string, headers, params map[string]string, result any) error {
	res, err := c.Get(path, body, headers, params)
	if err != nil {
		return err
	}

	return c.decode(*res, &result)
}

// Post sends a POST request and returns the body of the response, whatever its status is.
func (c *HttpClient) Post(path, body string, headers, params map[string]string) (*[]byte, error) {
	return c.request(http.MethodPost, path, body, headers, params)
}

// PostD sends a POST request and decodes the result into result, a pointer.
func (c *HttpClient) PostD(path, body string, headers, params map[string]string, result any) error {
	res, err := c.Post(path, body, headers, params)
	if err != nil {
		return err
	}

	return c.decode(*res, &result)
}

func (c *HttpClient) decode(data []byte, result any) error {
	var aRes ApiResult
	if err := json.Unmarshal(data, &aRes); err != nil {
		return err
	}

	if !aRes.IsSuccess() {
		errCode, errMsg := aRes.GetHead()

		return utils.NewError("Errorcode:", errCode, "-", errMsg)
	}

	return aRes.GetResult(&result)
}

func (c *HttpClient) request(method, path, body string, headers, params map[string]string) (*[]byte, error) {
	url := c.url + path

	request, err := http.NewRequestWithContext(context.Background(), method, url, strings.NewReader(body))
	if err != nil {
		return nil, err
	}

	request.Header.Set("Content-Type", "application/json; charset=UTF-8")

	for k, v := range headers {
		request.Header.Set(k, v)
	}

	query := request.URL.Query()
	for k, v := range params {
		query.Add(k, v)
	}

	query.Add("_", strconv.FormatInt(time.Now().Unix(), 10))

	request.URL.RawQuery = query.Encode()

	c.l.V("Request:", request.URL.String())

	resp, err := c.http.Do(request)
	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	c.l.V("Response:", respBody)

	return &respBody, nil
}
