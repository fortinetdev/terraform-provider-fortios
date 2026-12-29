package fortios

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io/ioutil"
	"log"
	"net/http"
	"net/url"
	"os"
	"time"

	fmgclient "github.com/fortinetdev/forti-sdk-go/fortimanager/sdkcore"
	"github.com/terraform-providers/terraform-provider-fortios/sdk/auth"
	forticlient "github.com/terraform-providers/terraform-provider-fortios/sdk/sdkcore"
)

// Config gets the authentication information from the given metadata
type Config struct {
	Hostname        string
	Token           string
	Username        string
	Password        string
	Insecure        *bool
	CABundle        string
	CABundleContent string
	Vdom            string
	UpdateIfExist   bool
	HTTPProxy       string

	FMG_Hostname string
	FMG_Username string
	FMG_Passwd   string
	FMG_Insecure *bool
	FMG_CABundle string

	PeerAuth   string
	CaCert     string
	ClientCert string
	ClientKey  string
}

// FortiClient contains the basic FortiOS SDK connection information to FortiOS
// It can be used to as a client of FortiOS for the plugin
// Now FortiClient contains two kinds of clients:
// Client is for FortiGate
// Client Fottimanager is for FortiManager
type FortiClient struct {
	//to sdk client
	Client             *forticlient.FortiSDKClient
	ClientFortimanager *fmgclient.FmgSDKClient
}

// CreateClient creates a FortiClient Object with the authentication information.
// It returns the FortiClient Object for the use when the plugin is initialized.
func (c *Config) CreateClient() (interface{}, error) {
	var fClient FortiClient

	bFOSExist := bFortiOSHostnameExist(c)
	bFMGExist := bFortiManagerHostnameExist(c)

	if bFOSExist {
		err := createFortiOSClient(&fClient, c)
		if err != nil {
			return nil, fmt.Errorf("Error create fortios client: %v", err)
		}
	}

	if bFMGExist {
		err := createFortiManagerClient(&fClient, c)
		if err != nil {
			return nil, fmt.Errorf("Error create fortimanager client: %v", err)
		}
	} else {
		fClient.ClientFortimanager = fmgclient.NewEmptyClient()
	}

	if !bFOSExist && !bFMGExist {
		return nil, fmt.Errorf("FortiOS or FortiManager, at least one of their hostnames should be set")
	}

	return &fClient, nil
}

var errConnectionSettingsUnknown = errors.New("the FortiOS connection settings are not known at plan time, so no request can be sent; they are resolved at apply")

type unconnectedTransport struct{}

func (unconnectedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		req.Body.Close()
	}
	return nil, errConnectionSettingsUnknown
}

// CreateUnconnectedClient returns a FortiClient that carries no connection settings and fails every request with errConnectionSettingsUnknown.
func (c *Config) CreateUnconnectedClient() (interface{}, error) {
	fc, err := forticlient.NewClient(&auth.Auth{}, &http.Client{Transport: unconnectedTransport{}})
	if err != nil {
		return nil, fmt.Errorf("Error create fortios client: %v", err)
	}

	return &FortiClient{
		Client:             fc,
		ClientFortimanager: fmgclient.NewEmptyClient(),
	}, nil
}

func bFortiOSHostnameExist(c *Config) bool {
	if c.Hostname == "" {
		if os.Getenv("FORTIOS_ACCESS_HOSTNAME") == "" {
			return false
		}
	}

	return true
}

func bFortiManagerHostnameExist(c *Config) bool {
	if c.FMG_Hostname == "" {
		if os.Getenv("FORTIOS_FMG_HOSTNAME") == "" {
			return false
		}
	}

	return true
}

func createFortiOSClient(fClient *FortiClient, c *Config) error {
	config := &tls.Config{}

	auth := auth.NewAuth(c.Hostname, c.Token, c.Username, c.Password, c.CABundle, c.CABundleContent, c.PeerAuth, c.CaCert, c.ClientCert, c.ClientKey, c.Vdom, c.HTTPProxy, c.UpdateIfExist)

	if auth.Hostname == "" {
		_, err := auth.GetEnvHostname()
		if err != nil {
			return fmt.Errorf("Error reading Hostname")
		}
	}

	if auth.Token == "" {
		_, err := auth.GetEnvToken()
		if err != nil {
			return fmt.Errorf("Error reading Token")
		}
	}

	if auth.Username == "" {
		_, err := auth.GetEnvUsername()
		if err != nil {
			return fmt.Errorf("Error reading Username")
		}
	}

	if auth.Password == "" {
		_, err := auth.GetEnvPassword()
		if err != nil {
			return fmt.Errorf("Error reading Password")
		}
	}

	if auth.Token == "" {
		if auth.Username == "" || auth.Password == "" {
			return fmt.Errorf("Please provider a valid API Token or Username and Password.")
		}
	}

	if auth.CABundle == "" {
		auth.GetEnvCABundle()
	}

	if auth.PeerAuth == "" {
		_, err := auth.GetEnvPeerAuth()
		if err != nil {
			return fmt.Errorf("Error reading PeerAuth")
		}
	}
	if auth.CaCert == "" {
		_, err := auth.GetEnvCaCert()
		if err != nil {
			return fmt.Errorf("Error reading CaCert")
		}
	}
	if auth.ClientCert == "" {
		_, err := auth.GetEnvClientCert()
		if err != nil {
			return fmt.Errorf("Error reading ClientCert")
		}
	}
	if auth.ClientKey == "" {
		_, err := auth.GetEnvClientKey()
		if err != nil {
			return fmt.Errorf("Error reading ClientKey")
		}
	}
	if auth.HTTPProxy == "ENV" {
		_, err := auth.GetEnvHTTPProxy()
		if err != nil {
			return fmt.Errorf("Error reading HTTP proxy")
		}
	}

	pool := x509.NewCertPool()

	if auth.CABundle != "" {
		if auth.CABundleContent != "" {
			return fmt.Errorf("\"cabundlefile\" and \"cabundlecontent\" could not exist at the same time! Please only configure one of them. If you are not configure \"cabundlefile\", please check the environment variable \"FORTIOS_CA_CABUNDLE\".")
		}

		f, err := os.Open(auth.CABundle)
		if err != nil {
			return fmt.Errorf("Error reading CA Bundle: %v", err)
		}
		defer f.Close()

		caBundle, err := ioutil.ReadAll(f)
		if err != nil {
			return fmt.Errorf("Error reading CA Bundle: %v", err)
		}

		if !pool.AppendCertsFromPEM([]byte(caBundle)) {
			return fmt.Errorf("Error reading CA Bundle")
		}
		config.RootCAs = pool
	} else if auth.CABundleContent != "" {
		if !pool.AppendCertsFromPEM([]byte(auth.CABundleContent)) {
			return fmt.Errorf("Error reading CA Bundle")
		}
		config.RootCAs = pool
	}

	if auth.PeerAuth == "enable" {
		if auth.CaCert != "" {
			caCertFile := auth.CaCert
			caCert, err := ioutil.ReadFile(caCertFile)
			if err != nil {
				return fmt.Errorf("client ioutil.ReadFile couldn't load cacert file: %v", err)
			}

			pool.AppendCertsFromPEM(caCert)
		}

		if auth.ClientCert == "" {
			return fmt.Errorf("User Cert file doesn't exist!")
		}

		if auth.ClientKey == "" {
			return fmt.Errorf("User Key file doesn't exist!")
		}

		clientCert, err := tls.LoadX509KeyPair(auth.ClientCert, auth.ClientKey)
		if err != nil {
			return fmt.Errorf("Client ioutil.ReadFile couldn't load clientCert/clientKey file: %v", err)
		}

		config.Certificates = []tls.Certificate{clientCert}
	}

	if c.Insecure == nil {
		// defaut value for Insecure is false
		b, _ := auth.GetEnvInsecure()
		config.InsecureSkipVerify = b
	} else {
		config.InsecureSkipVerify = *c.Insecure
	}

	if config.InsecureSkipVerify == false && auth.CABundle == "" && auth.CABundleContent == "" {
		return fmt.Errorf("Error getting CA Bundle, CA Bundle should be set when insecure is false")
	}

	tr := &http.Transport{
		TLSClientConfig: config,
	}

	if auth.HTTPProxy != "" {
		var httpProxy *url.URL
		httpProxy, err := url.Parse(auth.HTTPProxy)
		if err != nil {
			return fmt.Errorf("Error parsing HTTP proxy: %w", err)
		}
		tr.Proxy = http.ProxyURL(httpProxy)
	}

	client := &http.Client{
		Transport: tr,
		Timeout:   time.Second * 250,
	}

	fc, err := forticlient.NewClient(auth, client)

	if err != nil {
		return fmt.Errorf("connection error: %v", err)
	}

	err = fc.CheckUP()
	if err != nil {
		return err
	}

	err = fc.UpdateDeviceVersion()
	if err != nil {
		log.Printf("[Warning] Can not update device version: %v", err)
	}

	fClient.Client = fc

	return nil
}

func createFortiManagerClient(fClient *FortiClient, c *Config) error {
	if c.FMG_Hostname == "" {
		c.FMG_Hostname = os.Getenv("FORTIOS_FMG_HOSTNAME")
	}
	if c.FMG_Username == "" {
		c.FMG_Username = os.Getenv("FORTIOS_FMG_USERNAME")
	}
	if c.FMG_Passwd == "" {
		c.FMG_Passwd = os.Getenv("FORTIOS_FMG_PASSWORD")
	}
	if c.FMG_CABundle == "" {
		c.FMG_CABundle = os.Getenv("FORTIOS_FMG_CABUNDLE")
	}
	if c.FMG_Hostname == "" || c.FMG_Username == "" || c.FMG_Passwd == "" {
		return fmt.Errorf("Error: hostname, username and passwd are needed here for fortimanager")
	}

	config := &tls.Config{}
	if c.FMG_Insecure == nil {
		insec := os.Getenv("FORTIOS_FMG_INSECURE")
		if insec == "" || insec == "false" {
			config.InsecureSkipVerify = false
		} else if insec == "true" {
			config.InsecureSkipVerify = true
		} else {
			return fmt.Errorf("Error: FORTIOS_FMG_INSECURE shoule be false or true")
		}
	} else {
		config.InsecureSkipVerify = *c.FMG_Insecure
	}

	if !config.InsecureSkipVerify {
		if c.FMG_CABundle != "" {
			f, err := os.Open(c.FMG_CABundle)
			if err != nil {
				return fmt.Errorf("Error open CA Bundle file: %v", err)
			}
			defer f.Close()

			caBundle, err := ioutil.ReadAll(f)
			if err != nil {
				return fmt.Errorf("Error reading CA Bundle: %v", err)
			}

			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM([]byte(caBundle)) {
				return fmt.Errorf("Error appending cert from PEM")
			}
			config.RootCAs = pool
		} else {
			return fmt.Errorf("Error getting CA Bundle, CA Bundle should be set when insecure is false")
		}
	}

	tr := &http.Transport{
		TLSClientConfig: config,
	}

	client := &http.Client{
		Transport: tr,
	}
	fClient.ClientFortimanager = fmgclient.NewClient(c.FMG_Hostname, c.FMG_Username, c.FMG_Passwd, client)

	fClient.ClientFortimanager.DebugNum = 0

	session, err := fClient.ClientFortimanager.Login()
	if err != nil {
		return fmt.Errorf("FortiManager Login failed")
	}
	fClient.ClientFortimanager.SessionString = session
	fClient.ClientFortimanager.Init = true

	return nil
}
