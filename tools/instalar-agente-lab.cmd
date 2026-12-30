@echo off
setlocal EnableExtensions EnableDelayedExpansion

rem Instalador assistido do Anducore DMC Agent para laboratorio.
rem Copie este arquivo para a mesma pasta do MSI do agente.
rem Uso interativo: instalar-agente-lab.cmd [codigo-de-ativacao]
rem Uso silencioso/GPO: instalar-agente-lab.cmd CODIGO /qn
rem Alternativa para GPO: preencher DEPLOYMENT_ENROLLMENTCODE abaixo ou definir DMC_ENROLLMENT_CODE.

set "AGENT_VERSION=0.1.10"
set "SERVERURL=http://SEU-SERVIDOR-DMC:8080"
set "ALLOWINSECUREHTTP=1"
set "DEPLOYMENT_ENROLLMENTCODE="
set "MSI=%~dp0Anducore-DMC-Agent-%AGENT_VERSION%-x64.msi"
set "LOG=%~dp0dmc-agent-%AGENT_VERSION%-install.log"

set "ENROLLMENTCODE="
set "QUIET=0"
:parse_args
if "%~1"=="" goto args_done
if /i "%~1"=="/qn" (
    set "QUIET=1"
) else if "%ENROLLMENTCODE%"=="" (
    set "ENROLLMENTCODE=%~1"
)
shift
goto parse_args
:args_done

if "%ENROLLMENTCODE%"=="" if not "%DMC_ENROLLMENT_CODE%"=="" set "ENROLLMENTCODE=%DMC_ENROLLMENT_CODE%"
if "%ENROLLMENTCODE%"=="" if not "%DEPLOYMENT_ENROLLMENTCODE%"=="" set "ENROLLMENTCODE=%DEPLOYMENT_ENROLLMENTCODE%"

if "%QUIET%"=="0" (
    echo Anducore DMC Agent - instalacao de laboratorio
    echo Servidor: %SERVERURL%
    echo MSI esperado: %MSI%
    echo.
)

if not exist "%MSI%" (
    echo ERRO: MSI do agente nao encontrado.
    echo Coloque este script na mesma pasta de Anducore-DMC-Agent-%AGENT_VERSION%-x64.msi
    echo.
    if "%QUIET%"=="0" pause
    exit /b 1
)

if "%ENROLLMENTCODE%"=="" (
    if "%QUIET%"=="1" (
        echo ERRO: codigo de ativacao nao informado. Use: instalar-agente-lab.cmd CODIGO /qn
        exit /b 1
    )
    set /p "ENROLLMENTCODE=Informe o codigo de ativacao: "
)
if "%ENROLLMENTCODE%"=="" (
    echo ERRO: codigo de ativacao nao informado.
    echo.
    if "%QUIET%"=="0" pause
    exit /b 1
)

net session >nul 2>&1
if errorlevel 1 (
    if "%QUIET%"=="0" echo Elevacao de administrador necessaria. Solicitando UAC...
    set "ELEVATEARGS=%ENROLLMENTCODE%"
    if "%QUIET%"=="1" set "ELEVATEARGS=%ENROLLMENTCODE% /qn"
    powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "Start-Process -FilePath '%~f0' -ArgumentList '!ELEVATEARGS!' -Verb RunAs"
    exit /b 0
)

if "%QUIET%"=="0" (
    echo.
    echo Instalando agente %AGENT_VERSION%...
    echo Servidor: %SERVERURL%
    echo Log: %LOG%
    echo.
)

msiexec.exe /i "%MSI%" /qn SERVERURL="%SERVERURL%" ENROLLMENTCODE="%ENROLLMENTCODE%" ALLOWINSECUREHTTP=%ALLOWINSECUREHTTP% /l*v "%LOG%"
set "RC=%ERRORLEVEL%"

if "%QUIET%"=="0" (
    echo.
    if "%RC%"=="0" (
        echo Instalacao concluida com sucesso.
        echo O dispositivo deve aparecer como Aguardando autorizacao no painel do servidor.
    ) else (
        echo Instalacao falhou com codigo %RC%.
        echo Verifique o log em: %LOG%
    )
    echo.
    pause
)
exit /b %RC%
