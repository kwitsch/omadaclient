package omadaclient

import (
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kwitsch/omadaclient/httpclient"
	"github.com/kwitsch/omadaclient/log"
	"github.com/kwitsch/omadaclient/model"
	"github.com/kwitsch/omadaclient/utils"
)

const (
	// openAPIPageSize is the largest page that every list allows.
	openAPIPageSize = 100

	// tokenMargin is the time before its expiry at which an access token is replaced.
	tokenMargin = time.Minute

	codeGeneralError = -1
	codeTokenExpired = -44112
	codeTokenInvalid = -44113
	codeAgileSwitch  = -39742
)

// OpenAPICredentials is a credential of the Open API. Create it in the controller at
// Settings > Platform Integration > Open API. Set either APIKey or both ClientID and ClientSecret.
type OpenAPICredentials struct {
	APIKey       string // mode "API Key", controller 6.4 or later
	ClientID     string // mode "Client"
	ClientSecret string
}

func (c OpenAPICredentials) valid() bool {
	if c.APIKey != "" {
		return c.ClientID == "" && c.ClientSecret == ""
	}

	return c.ClientID != "" && c.ClientSecret != ""
}

// OpenAPIClient reads the data of one site with the official Open API. Its methods return the same types as
// those of SiteClient; fields that the Open API does not have stay empty. It is not safe for concurrent use.
type OpenAPIClient struct {
	http        *httpclient.HttpClient
	credentials OpenAPICredentials
	token       string
	tokenExpiry time.Time
	omadaId     string
	siteId      string
	l           *log.Log
}

// openAPIError is a failure that the controller reports.
type openAPIError struct {
	code int
	msg  string
}

func (e *openAPIError) Error() string {
	return utils.ToString("Errorcode:", e.code, "-", e.msg)
}

func hasCode(err error, codes ...int) bool {
	var apiErr *openAPIError

	return errors.As(err, &apiErr) && slices.Contains(codes, apiErr.code)
}

// NewOpenAPIClient connects to a local controller and looks up the site.
//
//   - url: address of the controller, for example https://192.168.0.2:8043
//   - siteName: name of the site as the web interface shows it; empty for the primary or the only site
//   - credentials: credential with the permission to view the site
//   - skipVerify: accept any TLS certificate; needed for an IP address as url or a self-signed certificate
//   - verbose: print every request and response, including access tokens; only for debugging
func NewOpenAPIClient(
	url, siteName string, credentials OpenAPICredentials, skipVerify, verbose bool,
) (*OpenAPIClient, error) {
	l := log.New("OpenAPIClient", verbose)

	l.V("New")

	if !credentials.valid() {
		return nil, l.E("Either an API key or a client ID with its client secret is needed.")
	}

	http, err := httpclient.NewClient(url, skipVerify, verbose)
	if err != nil {
		return nil, l.E(err)
	}

	result := &OpenAPIClient{http: http, credentials: credentials, l: l}

	ai, err := result.GetApiInfo()
	if err != nil {
		return nil, err
	}

	if ai.OmadacId == "" {
		return nil, l.E("Couldn't obtain Omada ID.")
	}

	result.omadaId = ai.OmadacId

	if err := result.findSite(siteName); err != nil {
		return nil, l.E(err)
	}

	return result, nil
}

type openAPISite struct {
	SiteID  string `json:"siteId"`
	Name    string `json:"name"`
	Primary bool   `json:"primary"`
}

func (c *OpenAPIClient) findSite(name string) error {
	sites, err := openAPIList[openAPISite](c, c.getPath("sites"), nil)
	if err != nil {
		return err
	}

	for _, site := range sites {
		// Controllers before 6.2 do not mark the primary site.
		if name != "" && site.Name == name || name == "" && (site.Primary || len(sites) == 1) {
			c.siteId = site.SiteID
			c.l.V("SiteId:", c.siteId)

			return nil
		}
	}

	if name == "" {
		return errors.New("the controller marks no primary site, a site name is needed")
	}

	return errors.New("Site " + name + " is not available for the credential")
}

// GetApiInfo returns the version and the ID of the controller. It needs no credential.
func (c *OpenAPIClient) GetApiInfo() (*model.ApiInfo, error) {
	c.l.V("ApiInfo")

	var result model.ApiInfo
	if err := c.http.GetD("/api/info", "", nil, nil, &result); err != nil {
		return nil, c.l.E(err)
	}

	c.l.ReturnSuccess()

	return &result, nil
}

// openAPIDevice is a device in the list. Its status is what the web API and the details call statusCategory.
type openAPIDevice struct {
	model.Device
	StatusCategory uint64 `json:"status"`
	Status         uint64 `json:"detailStatus"`
	ShowModel      string `json:"model"`
	Model          string `json:"modelName"`
}

// GetDevices returns the devices of the site. With detailed it calls GetDeviceDetails for each of them.
func (c *OpenAPIClient) GetDevices(detailed bool) (*[]model.Device, error) {
	c.l.V("GetDevices")

	devices, err := openAPIList[openAPIDevice](c, c.getSitePath("devices"), nil)
	if err != nil {
		return nil, c.l.E(err)
	}

	result := make([]model.Device, len(devices))

	for i, d := range devices {
		result[i] = d.Device
		result[i].Site = c.siteId
		result[i].Status = d.Status
		result[i].StatusCategory = d.StatusCategory
		result[i].Model = d.Model
		result[i].ShowModel = d.ShowModel

		if detailed {
			if err := c.GetDeviceDetails(&result[i]); err != nil {
				return nil, err
			}
		}
	}

	c.l.Return(result)

	return &result, nil
}

// GetDeviceDetails adds the details to device, which needs at least Type and Mac.
// It knows the types switch, gateway and ap; any other type is an error.
func (c *OpenAPIClient) GetDeviceDetails(device *model.Device) error {
	c.l.V("GetDeviceDetails")

	mac := url.PathEscape(device.Mac)
	details := *device

	var err error

	switch device.Type {
	case "switch":
		err = c.get(c.getSitePath("switches/"+mac), nil, nil, &details)
		if hasCode(err, codeAgileSwitch) {
			err = c.get(c.getSitePath("switches/es/"+mac), nil, nil, &details)
		}

		// The details of a switch have the model with its version, as ShowModel.
		if device.Model != "" {
			details.Model = device.Model
		}
	case "gateway":
		if err = c.get(c.getSitePath("gateways/"+mac), nil, nil, &details); err == nil {
			details.LanClientStats, err = c.lanStatus(mac)
		}
	case "ap":
		err = c.get(c.getSitePath("aps/"+mac), nil, nil, &details)
	default:
		return c.l.E("Unknown device type: " + device.Type)
	}

	if err != nil {
		return c.l.E(err)
	}

	*device = details

	c.l.Return(*device)

	return nil
}

// lanStatus returns the addresses and counters of a gateway in its networks. Some controllers cannot read them
// from the gateway and always answer with a general error. The addresses are then those of the network
// configuration, and the counters stay empty.
func (c *OpenAPIClient) lanStatus(mac string) ([]model.DeviceLanClientStat, error) {
	var result []model.DeviceLanClientStat

	err := c.get(c.getSitePath("gateways/"+mac+"/lan-status"), nil, nil, &result)
	if !hasCode(err, codeGeneralError) {
		return result, err
	}

	c.l.V("No LAN status, using the network configuration:", err)

	networks, err := c.GetNetworks()
	if err != nil {
		return nil, err
	}

	for _, network := range *networks {
		// A network without a subnet has no address of the gateway.
		if ip, _, ok := strings.Cut(network.GatewaySubnet, "/"); ok {
			result = append(result, model.DeviceLanClientStat{LanName: network.Name, Vlan: network.Vlan, IP: ip})
		}
	}

	return result, nil
}

// GetClients returns the active clients of the site. With detailed it calls GetClientDetails for each of them.
func (c *OpenAPIClient) GetClients(detailed bool) (*[]model.Client, error) {
	c.l.V("GetClients")

	clients, err := openAPIList[model.Client](c, c.getSitePath("clients"), nil)
	if err != nil {
		return nil, c.l.E(err)
	}

	if detailed {
		for i := range clients {
			if err := c.GetClientDetails(&clients[i]); err != nil {
				return nil, err
			}
		}
	}

	c.l.Return(clients)

	return &clients, nil
}

// GetClientDetails adds the details to client, which needs at least Mac.
func (c *OpenAPIClient) GetClientDetails(client *model.Client) error {
	c.l.V("GetClientDetails")

	if err := c.get(c.getSitePath("clients/"+url.PathEscape(client.Mac)), nil, nil, client); err != nil {
		return c.l.E(err)
	}

	c.l.Return(*client)

	return nil
}

type openAPIIpv6Config struct {
	Proto  int `json:"proto"`
	Enable int `json:"enable"`
}

// openAPINetwork is a network in the list. The fields below differ from the web API.
type openAPINetwork struct {
	model.Network
	Purpose              int                       `json:"purpose"`
	DhcpSettings         model.NetworkDhcpSettings `json:"dhcpSettingsVO"`
	LanNetworkIpv6Config *openAPIIpv6Config        `json:"lanNetworkIpv6Config"`
	// Controllers before 6.4 use this spelling.
	LanNeworkIpv6Config *openAPIIpv6Config `json:"lanNeworkIpv6Config"`
}

func (n *openAPINetwork) toModel(siteID string) model.Network {
	result := n.Network
	result.Site = siteID
	result.DhcpSettings = n.DhcpSettings
	result.Purpose = name(n.Purpose, "vlan", "interface")

	config := n.LanNetworkIpv6Config
	if config == nil {
		config = n.LanNeworkIpv6Config
	}

	if config != nil {
		result.LanNetworkIpv6Config = model.NetworkLanNetworkIpv6Config{
			Proto:  name(config.Proto, "none", "DHCPv6", "SLAAC+Stateless DHCP", "SLAAC+RDNSS", "passthrough"),
			Enable: config.Enable,
		}
	}

	return result
}

// name returns the name of a numeric value, or the number if it is unknown.
func name(value int, names ...string) string {
	if value >= 0 && value < len(names) {
		return names[value]
	}

	return strconv.Itoa(value)
}

// GetNetworks returns the LAN networks of the site.
func (c *OpenAPIClient) GetNetworks() (*[]model.Network, error) {
	c.l.V("GetNetworks")

	// Since 6.4 the controller rejects this path without the header. Earlier versions do not know the header
	// and answer with their version 1, which has the same fields.
	headers := map[string]string{"api-version": "v2"}

	networks, err := openAPIList[openAPINetwork](c, c.getSitePath("lan-networks"), headers)
	if err != nil {
		return nil, c.l.E(err)
	}

	result := make([]model.Network, len(networks))
	for i := range networks {
		result[i] = networks[i].toModel(c.siteId)
	}

	c.l.Return(result)

	return &result, nil
}

// Close does nothing: the Open API has no session to end. It lets a caller use both clients in the same way.
func (c *OpenAPIClient) Close() {
	c.l.V("Close")
}

func (c *OpenAPIClient) getPath(endPoint string) string {
	return "/openapi/v1/" + c.omadaId + "/" + endPoint
}

func (c *OpenAPIClient) getSitePath(endPoint string) string {
	return c.getPath("sites/" + c.siteId + "/" + endPoint)
}

// openAPIList reads all pages of a list.
func openAPIList[T any](c *OpenAPIClient, path string, headers map[string]string) ([]T, error) {
	result := []T{}

	for page := 1; ; page++ {
		var res struct {
			TotalRows int `json:"totalRows"`
			Data      []T `json:"data"`
		}

		params := map[string]string{"page": strconv.Itoa(page), "pageSize": strconv.Itoa(openAPIPageSize)}
		if err := c.get(path, headers, params, &res); err != nil {
			return nil, err
		}

		result = append(result, res.Data...)

		// The list can shrink while its pages are read.
		if len(res.Data) == 0 || len(result) >= res.TotalRows {
			return result, nil
		}
	}
}

// get sends an authorized request. It replaces an access token once if the controller rejects it.
func (c *OpenAPIClient) get(path string, headers, params map[string]string, result any) error {
	err := c.getOnce(path, headers, params, result)
	if c.credentials.APIKey == "" && hasCode(err, codeTokenExpired, codeTokenInvalid) {
		c.token = ""
		err = c.getOnce(path, headers, params, result)
	}

	return err
}

func (c *OpenAPIClient) getOnce(path string, headers, params map[string]string, result any) error {
	authorization, err := c.authorization()
	if err != nil {
		return err
	}

	all := map[string]string{"Authorization": authorization}
	maps.Copy(all, headers)

	body, err := c.http.Get(path, "", all, params)
	if err != nil {
		return err
	}

	return decodeOpenAPI(*body, result)
}

// authorization returns the value of the header Authorization and obtains an access token when it needs one.
func (c *OpenAPIClient) authorization() (string, error) {
	if c.credentials.APIKey != "" {
		return "Bearer " + c.credentials.APIKey, nil
	}

	if c.token != "" && time.Now().Before(c.tokenExpiry) {
		return "AccessToken=" + c.token, nil
	}

	body, err := json.Marshal(map[string]string{
		"omadacId":      c.omadaId,
		"client_id":     c.credentials.ClientID,
		"client_secret": c.credentials.ClientSecret,
	})
	if err != nil {
		return "", err
	}

	// The refresh token is not used: that request has the secret in its URL, which ends up in logs and errors.
	params := map[string]string{"grant_type": "client_credentials"}

	start := time.Now()

	res, err := c.http.Post("/openapi/authorize/token", string(body), nil, params)
	if err != nil {
		return "", err
	}

	var token struct {
		AccessToken string `json:"accessToken"`
		ExpiresIn   int64  `json:"expiresIn"`
	}
	if err := decodeOpenAPI(*res, &token); err != nil {
		return "", err
	}

	if token.AccessToken == "" {
		return "", errors.New("couldn't obtain access token")
	}

	c.token = token.AccessToken
	c.tokenExpiry = start.Add(time.Duration(token.ExpiresIn)*time.Second - tokenMargin)

	return "AccessToken=" + c.token, nil
}

func decodeOpenAPI(data []byte, result any) error {
	var res httpclient.ApiResult
	if err := json.Unmarshal(data, &res); err != nil {
		return err
	}

	if !res.IsSuccess() {
		return &openAPIError{code: res.ErrorCode, msg: res.Msg}
	}

	return res.GetResult(result)
}
