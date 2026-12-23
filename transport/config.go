package transport

import (
	"bytes"
	"fmt"
	"github.com/pelletier/go-toml/v2"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const configFileName = "config.toml"

const (
	defaultSingleBandwidth = int64(128)
	defaultTotalBandwidth  = int64(1024)
)

type RuntimeConfig struct {
	LANGroups          [][]netip.Prefix
	Bind               string
	HTTPPort           int
	NATPort            int
	IDPort             int
	RelayPort          int
	WebSocketPort      int
	WebAPIPort         int
	DualStackRelay     bool
	RelayServers       []string
	AlwaysUseRelay     bool
	RendezvousServers  []string
	ConfigSerial       int32
	UDPReceiveBuffer   int
	SingleBandwidth    int64
	TotalBandwidth     int64
	Blocklist          []string
	Blacklist          []string
	LimitSpeed         int64
	DowngradeThreshold float64
	DowngradeAfter     int64
	DataDirectory      string
	LogPath            string
	LogLevel           string
	LogColor           bool
	MaxLogSize         int64
	MaxLogFiles        int
	MaxConnections     int64
	MaxFrameSize       uint
	EnforceKey         bool
	EnforceRelayKey    bool
	RelayBufferSize    int
}

type configFile struct {
	Base  baseConfig  `toml:"base"`
	Log   logConfig   `toml:"log"`
	Extra extraConfig `toml:"extra"`
}

type baseConfig struct {
	Listen            string          `toml:"listen"`
	DualStackRelay    bool            `toml:"dual_stack_relay"`
	RelayServers      relayServerList `toml:"relay_servers"`
	RendezvousServers []string        `toml:"rendezvous_servers"`
	ConfigSerial      int32           `toml:"config_serial"`
	HTTPPort          int             `toml:"http_port"`
	NATPort           int             `toml:"nat_port"`
	IDPort            int             `toml:"id_port"`
	RelayPort         int             `toml:"relay_port"`
	WebSocketPort     int             `toml:"websocket_port"`
	WebAPIPort        int             `toml:"web_api_port"`
	DataDirectory     string          `toml:"data_dir"`
}

type relayServerList []string

func (servers *relayServerList) UnmarshalTOML(data []byte) error {
	var single string
	if err := toml.Unmarshal(data, &single); err == nil {
		*servers = relayServerList{single}
		return nil
	}

	var multiple []string
	if err := toml.Unmarshal(data, &multiple); err != nil {
		return fmt.Errorf("relay_servers must be a string or an array of strings: %w", err)
	}
	*servers = relayServerList(multiple)
	return nil
}

type logConfig struct {
	Path     string `toml:"log_path"`
	Level    string `toml:"log_level"`
	Color    bool   `toml:"log_color"`
	MaxSize  int64  `toml:"max_size"`
	MaxFiles int    `toml:"max_files"`
}

type extraConfig struct {
	LANGroups          [][]netip.Prefix `toml:"lan_groups"`
	AlwaysUseRelay     bool             `toml:"always_use_relay"`
	UDPReceiveBuffer   int              `toml:"udp_receive_buffer"`
	SingleBandwidth    int64            `toml:"single_bandwidth"`
	TotalBandwidth     int64            `toml:"total_bandwidth"`
	Blocklist          []string         `toml:"blocklist"`
	Blacklist          []string         `toml:"blacklist"`
	LimitSpeed         int64            `toml:"limit_speed"`
	DowngradeThreshold float64          `toml:"downgrade_threshold"`
	DowngradeAfter     int64            `toml:"downgrade_start_check"`
	MaxConnections     int64            `toml:"max_connections"`
	MaxFrameSize       uint             `toml:"max_frame_size"`
	EnforceKey         bool             `toml:"enforce_key"`
	EnforceRelayKey    bool             `toml:"enforce_relay_key"`
	RelayBufferSize    int              `toml:"relay_buffer_size"`
}

var Config RuntimeConfig

// LoadConfig applies an optional external file over the embedded defaults before startup.
func LoadConfig(defaults []byte, path string) error {
	if path == "" {
		path = os.Getenv("RUSTDESK_CONFIG")
	}
	required := path != ""
	if !required {
		path = configFileName
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve config %s: %w", path, err)
	}
	loaded, err := loadConfig(defaults, absolute, required)
	if err != nil {
		return err
	}
	Config = loaded
	PortHTTPAPI = Config.HTTPPort
	PortNAT = Config.NATPort
	PortSignal = Config.IDPort
	PortRelay = Config.RelayPort
	PortWS = Config.WebSocketPort
	PortWebAPI = Config.WebAPIPort
	return nil
}

func loadConfig(defaults []byte, path string, required bool) (RuntimeConfig, error) {
	var file configFile
	decode := func(data []byte) error {
		decoder := toml.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		return decoder.Decode(&file)
	}
	if err := decode(defaults); err != nil {
		return RuntimeConfig{}, fmt.Errorf("parse embedded defaults: %w", err)
	}

	// Preserve the existing key and log locations for standalone binaries.
	configDirectory := executableDir()
	file.Base.DataDirectory = resolveConfigPath(configDirectory, file.Base.DataDirectory)
	file.Log.Path = resolveConfigPath(configDirectory, file.Log.Path)
	data, err := os.ReadFile(path)
	if err == nil {
		if err := decode(data); err != nil {
			return RuntimeConfig{}, fmt.Errorf("parse config %s: %w", path, err)
		}
		configDirectory = filepath.Dir(path)
	} else if required || !os.IsNotExist(err) {
		return RuntimeConfig{}, fmt.Errorf("read config: %w", err)
	}
	for _, group := range file.Extra.LANGroups {
		if len(group) == 0 {
			return RuntimeConfig{}, fmt.Errorf("empty lan_groups entry")
		}
		for _, prefix := range group {
			if !prefix.IsValid() || prefix.Bits() == 0 || prefix != prefix.Masked() {
				return RuntimeConfig{}, fmt.Errorf("invalid LAN network %s", prefix)
			}
		}
	}
	config := RuntimeConfig{
		LANGroups: file.Extra.LANGroups,
		Bind:      file.Base.Listen, DualStackRelay: file.Base.DualStackRelay,
		RelayServers: []string(file.Base.RelayServers), RendezvousServers: file.Base.RendezvousServers, ConfigSerial: file.Base.ConfigSerial,
		AlwaysUseRelay: file.Extra.AlwaysUseRelay, UDPReceiveBuffer: file.Extra.UDPReceiveBuffer,
		SingleBandwidth: file.Extra.SingleBandwidth, TotalBandwidth: file.Extra.TotalBandwidth, Blocklist: file.Extra.Blocklist,
		Blacklist: file.Extra.Blacklist, LimitSpeed: file.Extra.LimitSpeed, DowngradeThreshold: file.Extra.DowngradeThreshold, DowngradeAfter: file.Extra.DowngradeAfter,
		HTTPPort: file.Base.HTTPPort, NATPort: file.Base.NATPort, IDPort: file.Base.IDPort,
		RelayPort: file.Base.RelayPort, WebSocketPort: file.Base.WebSocketPort, WebAPIPort: file.Base.WebAPIPort,
		DataDirectory: file.Base.DataDirectory, LogPath: file.Log.Path,
		LogLevel: file.Log.Level, LogColor: file.Log.Color,
		MaxLogSize: file.Log.MaxSize, MaxLogFiles: file.Log.MaxFiles,
		MaxConnections: file.Extra.MaxConnections, MaxFrameSize: file.Extra.MaxFrameSize,
		EnforceKey: file.Extra.EnforceKey, EnforceRelayKey: file.Extra.EnforceRelayKey, RelayBufferSize: file.Extra.RelayBufferSize,
	}
	config.DataDirectory = resolveConfigPath(configDirectory, config.DataDirectory)
	config.LogPath = resolveConfigPath(configDirectory, config.LogPath)
	if config.SingleBandwidth == 0 {
		config.SingleBandwidth = defaultSingleBandwidth
	}
	if config.TotalBandwidth == 0 {
		config.TotalBandwidth = defaultTotalBandwidth
	}
	return config, nil
}

func resolveConfigPath(directory, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(directory, path)
}

func executableDir() string {
	executable, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(executable)
}

func ListenAddress(port int) string { return net.JoinHostPort(Config.Bind, strconv.Itoa(port)) }
func DataDir() string               { return Config.DataDirectory }

func PrepareDataDir() error {
	ports := map[string]int{
		"http_port": Config.HTTPPort, "nat_port": Config.NATPort,
		"id_port": Config.IDPort, "relay_port": Config.RelayPort,
		"websocket_port": Config.WebSocketPort, "web_api_port": Config.WebAPIPort,
	}
	usedPorts := make(map[int]string, len(ports))
	for name, port := range ports {
		if port < 1 || port > 65535 {
			return fmt.Errorf("%s must be between 1 and 65535", name)
		}
		if previous, exists := usedPorts[port]; exists {
			return fmt.Errorf("%s and %s cannot both use port %d", previous, name, port)
		}
		usedPorts[port] = name
	}
	if Config.ConfigSerial < 0 || Config.UDPReceiveBuffer < 0 || Config.SingleBandwidth < 0 || Config.TotalBandwidth < 0 || Config.SingleBandwidth > 1000000 || Config.TotalBandwidth > 1000000 {
		return fmt.Errorf("invalid config_serial, udp_receive_buffer or bandwidth (0..1000000 Mb/s)")
	}
	for _, address := range Config.RelayServers {
		if strings.TrimSpace(address) == "" {
			return fmt.Errorf("relay_servers contains empty address")
		}
	}
	if Config.LimitSpeed < 0 || Config.LimitSpeed > 1000000 || Config.DowngradeAfter < 0 || Config.DowngradeThreshold < 0 || Config.DowngradeThreshold > 1 {
		return fmt.Errorf("invalid relay downgrade settings")
	}
	for _, entry := range append(append([]string(nil), Config.Blocklist...), Config.Blacklist...) {
		if _, err := netip.ParseAddr(entry); err != nil {
			if _, err := netip.ParsePrefix(entry); err != nil {
				return fmt.Errorf("invalid blocklist entry %q", entry)
			}
		}
	}
	if Config.Bind == "" {
		return fmt.Errorf("bind must not be empty")
	}
	if Config.DataDirectory == "" || Config.LogPath == "" {
		return fmt.Errorf("data_dir and log_path must not be empty")
	}
	if Config.MaxConnections < 1 || Config.MaxFrameSize < 1024 {
		return fmt.Errorf("invalid max_connections or max_frame_size")
	}
	if Config.RelayBufferSize != 0 && (Config.RelayBufferSize < 64<<10 || Config.RelayBufferSize > 16<<20) {
		return fmt.Errorf("relay_buffer_size must be 0 or between 65536 and 16777216 bytes")
	}
	if Config.LogLevel != "debug" && Config.LogLevel != "info" && Config.LogLevel != "warn" && Config.LogLevel != "error" {
		return fmt.Errorf("invalid log_level %q", Config.LogLevel)
	}
	if Config.MaxLogSize < 1024 {
		return fmt.Errorf("log.max_size must be at least 1024 bytes")
	}
	if Config.MaxLogFiles < 1 || Config.MaxLogFiles > 100 {
		return fmt.Errorf("log.max_files must be between 1 and 100")
	}
	return os.MkdirAll(Config.DataDirectory, 0700)
}
