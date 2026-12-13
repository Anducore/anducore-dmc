package deploy

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/oiweiwei/go-msrpc/dcerpc"
	"github.com/oiweiwei/go-msrpc/msrpc/epm/epm/v3"
	"github.com/oiweiwei/go-msrpc/msrpc/scmr/svcctl/v2"
	"github.com/oiweiwei/go-msrpc/smb2"
	"github.com/oiweiwei/go-msrpc/ssp"
	"github.com/oiweiwei/go-msrpc/ssp/credential"
	"github.com/oiweiwei/go-msrpc/ssp/gssapi"

	_ "github.com/oiweiwei/go-msrpc/msrpc/erref/ntstatus"
	_ "github.com/oiweiwei/go-msrpc/msrpc/erref/win32"
)

// scmClient encapsula o controle remoto de serviços via RPC puro sobre o
// pipe SMB \pipe\svcctl. Diferente das APIs nativas do Windows (sc.exe,
// OpenSCManager), a sessão SMB é criada pela própria biblioteca com as
// credenciais efêmeras, sem depender de sessão/impersonação do sistema
// operacional — o mesmo modelo usado pelo PsExec internamente.
type scmClient struct {
	conn dcerpc.Conn
	cli  svcctl.SvcctlClient
	scm  *svcctl.Handle
}

const (
	scManagerAllAccess     = 0xF003F
	serviceAllAccess       = 0xF01FF
	serviceWin32OwnProcess = 0x10
	serviceDemandStart     = 3
	serviceErrorNormal     = 0
)

// scmGlobalMutex serializa o registro de credenciais efêmeras no contexto
// global da biblioteca MSRPC. Como todos os alvos Windows de um lote usam
// as mesmas credenciais, a contenção entre alvos paralelos é irrelevante.
var scmGlobalMutex sync.Mutex

// openSCMClient conecta ao Service Control Manager remoto usando MSRPC
// sobre SMB na porta 445, autenticando com as credenciais da operação.
func openSCMClient(ctx context.Context, host, username, password string) (*scmClient, error) {
	scmGlobalMutex.Lock()
	gssapi.AddCredential(credential.NewFromPassword(username, password))
	gssapi.AddMechanism(ssp.SPNEGO)
	gssapi.AddMechanism(ssp.NTLM)
	scmGlobalMutex.Unlock()

	ctx = gssapi.NewSecurityContext(ctx)

	dialer := smb2.NewDialer(
		smb2.WithDialect(smb2.SMB311),
		smb2.WithSecurity(gssapi.WithTargetName(host)),
	)

	conn, err := dcerpc.Dial(ctx, host,
		epm.EndpointMapper(ctx, host),
		dcerpc.WithSMBDialer(dialer),
	)
	if err != nil {
		return nil, friendlyMSRPCError(err, host)
	}

	cli, err := svcctl.NewSvcctlClient(ctx, conn, dcerpc.WithInsecure())
	if err != nil {
		conn.Close(ctx)
		return nil, friendlyMSRPCError(err, host)
	}

	scmResp, err := cli.OpenSCMW(ctx, &svcctl.OpenSCMWRequest{
		MachineName:   host,
		DesiredAccess: scManagerAllAccess,
	})
	if err != nil {
		conn.Close(ctx)
		return nil, friendlyMSRPCError(err, host)
	}
	if scmResp.Return != 0 {
		_ = conn.Close(ctx)
		return nil, friendlyMSRPCCode(int(scmResp.Return), "abrir o gerenciador de serviços")
	}
	return &scmClient{conn: conn, cli: cli, scm: scmResp.SCM}, nil
}

func (c *scmClient) close(ctx context.Context) {
	if c.scm != nil {
		_, _ = c.cli.CloseService(ctx, &svcctl.CloseServiceRequest{ServiceObject: c.scm})
	}
	if c.conn != nil {
		_ = c.conn.Close(ctx)
	}
}

// deleteService remove um serviço remoto pelo nome, tolerando inexistência.
func (c *scmClient) deleteService(ctx context.Context, name string) {
	openResp, err := c.cli.OpenServiceW(ctx, &svcctl.OpenServiceWRequest{
		ServiceManager: c.scm,
		ServiceName:    name,
		DesiredAccess:  serviceAllAccess,
	})
	if err != nil || openResp.Return != 0 || openResp.Service == nil {
		return
	}
	_, _ = c.cli.DeleteService(ctx, &svcctl.DeleteServiceRequest{Service: openResp.Service})
	_, _ = c.cli.CloseService(ctx, &svcctl.CloseServiceRequest{ServiceObject: openResp.Service})
}

// runServiceCommand cria um serviço temporário que executa a linha de
// comando indicada e o inicia. Como cmd.exe não responde ao SCM, o timeout
// 1053 é esperado e significa que o processo foi criado; outros códigos são
// erro. O serviço permanece registrado para consulta e remoção posterior.
func (c *scmClient) runServiceCommand(ctx context.Context, name, commandLine string) error {
	createResp, err := c.cli.CreateServiceW(ctx, &svcctl.CreateServiceWRequest{
		ServiceManager: c.scm,
		ServiceName:    name,
		DisplayName:    name,
		DesiredAccess:  serviceAllAccess,
		ServiceType:    serviceWin32OwnProcess,
		StartType:      serviceDemandStart,
		ErrorControl:   serviceErrorNormal,
		BinaryPathName: commandLine,
	})
	if err != nil {
		return friendlyMSRPCError(err, "")
	}
	if createResp.Return != 0 {
		return friendlyMSRPCCode(int(createResp.Return), "criar o serviço remoto de instalação")
	}

	startResp, startErr := c.cli.StartServiceW(ctx, &svcctl.StartServiceWRequest{
		Service: createResp.Service,
	})
	if startResp != nil && startResp.Return == 1053 {
		// esperado: cmd.exe não responde ao SCM mas continua executando
		return nil
	}
	if startErr != nil {
		message := strings.ToLower(startErr.Error())
		if strings.Contains(message, "1053") || strings.Contains(message, "service_request_timeout") {
			return nil
		}
		return fmt.Errorf("iniciar a instalação remota falhou: %s", friendlyMSRPCError(startErr, "").Error())
	}
	if startResp != nil && startResp.Return != 0 && startResp.Return != 1053 {
		return friendlyMSRPCCode(int(startResp.Return), "iniciar o serviço remoto de instalação")
	}
	return nil
}

// serviceExists verifica se um serviço existe no destino.
func (c *scmClient) serviceExists(ctx context.Context, name string) bool {
	openResp, err := c.cli.OpenServiceW(ctx, &svcctl.OpenServiceWRequest{
		ServiceManager: c.scm,
		ServiceName:    name,
		DesiredAccess:  0x4, // SERVICE_QUERY_STATUS
	})
	if err != nil || openResp.Return != 0 || openResp.Service == nil {
		return false
	}
	_, _ = c.cli.CloseService(ctx, &svcctl.CloseServiceRequest{ServiceObject: openResp.Service})
	return true
}

// friendlyMSRPCError traduz falhas de transporte/autenticação MSRPC.
func friendlyMSRPCError(err error, host string) error {
	message := strings.ToLower(err.Error())
	switch {
	case strings.Contains(message, "logon_failure") || strings.Contains(message, "logon failure") || strings.Contains(message, "1326") || strings.Contains(message, "status_logon_failure"):
		return fmt.Errorf("usuário ou senha incorretos para o destino; para conta local use o formato USUÁRIO, .\\USUÁRIO ou NOMEDAMAQUINA\\USUÁRIO com uma única barra")
	case strings.Contains(message, "access_denied") || strings.Contains(message, "access is denied") || strings.Contains(message, "acesso negado"):
		return errors.New("acesso negado pelo destino: a conta precisa ser administradora local; em redes workgroup, contas locais diferentes de Administrator exigem o ajuste LocalAccountTokenFilterPolicy documentado no runbook")
	case strings.Contains(message, "connection refused") || strings.Contains(message, "refused"):
		return fmt.Errorf("a porta 445 recusou a conexão: o compartilhamento de arquivos está desabilitado ou filtrado no destino %s", host)
	case strings.Contains(message, "timeout") || strings.Contains(message, "deadline") || strings.Contains(message, "unreachable") || strings.Contains(message, "no route"):
		return fmt.Errorf("o destino %s não respondeu na porta 445: verifique se está ligado e se o firewall libera SMB", host)
	case strings.Contains(message, "no such host") || strings.Contains(message, "cannot find") || strings.Contains(message, "dial"):
		return fmt.Errorf("o nome ou endereço %q não pôde ser resolvido ou alcançado na rede; confira o nome ou use o endereço IP", host)
	}
	if len(message) > 180 {
		message = message[:180]
	}
	return fmt.Errorf("falha na comunicação SMB/RPC com o destino: %s", err.Error())
}

// friendlyMSRPCCode traduz códigos Win32 retornados pelas operações SCM.
func friendlyMSRPCCode(code int, operation string) error {
	switch code {
	case 5:
		return fmt.Errorf("%s: acesso negado pelo destino — a conta precisa ser administradora local e, em redes workgroup, contas locais diferentes de Administrator exigem o ajuste LocalAccountTokenFilterPolicy (reg add HKLM\\SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\Policies\\System /v LocalAccountTokenFilterPolicy /t REG_DWORD /d 1 /f no destino)", operation)
	case 1060:
		return fmt.Errorf("%s: o serviço não existe no destino", operation)
	case 1073:
		return fmt.Errorf("%s: já existe um serviço conflitante no destino; tente novamente", operation)
	}
	return fmt.Errorf("%s falhou com código %d no destino", operation, code)
}
