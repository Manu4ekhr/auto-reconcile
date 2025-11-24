package sftp

import (
    "context"
    "crypto/sha256"
    "errors"
    "fmt"
    "io"
    "net"
    "os"
    "path"
    "strings"
    "time"

    "auto-reconcile/internal/config"
    "auto-reconcile/internal/logger"

    sftppkg "github.com/pkg/sftp"
    "golang.org/x/crypto/ssh"
)

type Client struct {
    cfg    config.Config
    ssh    *ssh.Client
    client *sftppkg.Client
}

func New(cfg config.Config) (*Client, error) {
    log := logger.Log

    sshCfg := &ssh.ClientConfig{
        User: cfg.SFTP.User,
        Auth: []ssh.AuthMethod{
            ssh.Password(cfg.SFTP.Password),
        },
        HostKeyCallback: ssh.InsecureIgnoreHostKey(),
        Timeout:         30 * time.Second,
    }
    addr := net.JoinHostPort(cfg.SFTP.Host, fmt.Sprintf("%d", cfg.SFTP.Port))
    sshClient, err := ssh.Dial("tcp", addr, sshCfg)
    if err != nil {
        log.WithError(err).Error("failed to dial SSH")
        return nil, fmt.Errorf("ssh dial: %w", err)
    }
    sftpClient, err := sftppkg.NewClient(sshClient)
    if err != nil {
        log.WithError(err).Error("failed to create SFTP client")
        sshClient.Close()
        return nil, fmt.Errorf("new sftp client: %w", err)
    }
    log.Info("SFTP client connected")
    return &Client{cfg: cfg, ssh: sshClient, client: sftpClient}, nil
}

func (c *Client) Close() error {
    if c.client != nil {
        c.client.Close()
    }
    if c.ssh != nil {
        return c.ssh.Close()
    }
    return nil
}

func (c *Client) Upload(ctx context.Context, data []byte, role string) error {
    log := logger.Log.WithField("role", role)

    now := time.Now()
    if now.Hour() < 8 || now.Hour() > 17 {
        return errors.New("отправка возможна только с 08:00 до 17:00")
    }
    targetDate := now.AddDate(0, 0, -1).Format("2006-01-02")

    var remoteDir string
    switch role {
    case "agent":
        remoteDir = c.cfg.SFTP.Dirs.AgentIn
    default:
        remoteDir = c.cfg.SFTP.Dirs.VendorIn
    }
    filename := fmt.Sprintf("humo_partner_%s_reg-in.csv", targetDate)
    remotePath := path.Join(remoteDir, filename)

    log = log.WithField("remotePath", remotePath)
    if err := c.client.MkdirAll(path.Dir(remotePath)); err != nil {
        log.WithError(err).Error("failed to create remote directory")
        return fmt.Errorf("sftp mkdir: %w", err)
    }
    f, err := c.client.OpenFile(remotePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC)
    if err != nil {
        log.WithError(err).Error("failed to open remote file")
        return fmt.Errorf("sftp open file: %w", err)
    }
    defer f.Close()
    if _, err := f.Write(data); err != nil {
        log.WithError(err).Error("failed to write remote file")
        return fmt.Errorf("sftp write: %w", err)
    }
    log.Info("file uploaded successfully")
    return nil
}

func (c *Client) Download(ctx context.Context, remotePath string) ([]byte, error) {
    log := logger.Log.WithField("remotePath", remotePath)
    f, err := c.client.Open(remotePath)
    if err != nil {
        log.WithError(err).Error("failed to open remote file")
        return nil, fmt.Errorf("sftp open: %w", err)
    }
    defer f.Close()
    log.Info("file downloaded successfully")
    return io.ReadAll(f)
}

func (c *Client) List(ctx context.Context, remoteDir string) ([]string, error) {
    log := logger.Log.WithField("remoteDir", remoteDir)
    entries, err := c.client.ReadDir(remoteDir)
    if err != nil {
        log.WithError(err).Error("failed to read remote directory")
        return nil, fmt.Errorf("sftp read dir: %w", err)
    }
    var names []string
    for _, fi := range entries {
        if fi.IsDir() || strings.HasPrefix(fi.Name(), ".") {
            continue
        }
        names = append(names, fi.Name())
    }
    log.WithField("count", len(names)).Info("files listed")
    return names, nil
}

func Hash(data []byte) string {
    h := sha256.Sum256(data)
    return fmt.Sprintf("%x", h[:])
}