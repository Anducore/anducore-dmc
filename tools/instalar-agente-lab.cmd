@echo off
setlocal EnableExtensions

rem Instalador assistido do Anducore DMC Agent para laboratorio.
rem Copie este arquivo para a mesma pasta do MSI do agente.
rem Uso: instalar-agente-lab.cmd [codigo-de-ativacao]

set "AGENT_VERSION=0.1.4"
set "SERVERURL=http://198.51.100.10:8080"
set "ALLOWINSECUREHTTP=1"
set "MSI=%~dp0Anducore-DMC-Agent-%AGENT_VERSION%-x64.msi"
set "LOG=%~dp0dmc-agent-%AGENT_VERSION%-install.log"

echo Anducore DMC Agent - instalacao de laboratorio
echo Servidor: %SERVERURL%
echo MSI esperado: %MSI%
echo.

if not exist "%MSI%" (
    echo ERRO: MSI do agente nao encontrado.
    echo Coloque este script na mesma pasta de Anducore-DMC-Agent-%AGENT_VERSION%-x64.msi
    echo.
    pause
    exit /b 1
)

set "ENROLLMENTCODE=%~1"
if "%ENROLLMENTCODE%"=="" (
    set /p "ENROLLMENTCODE=Informe o codigo de ativacao: "
)
if "%ENROLLMENTCODE%"=="" (
    echo ERRO: codigo de ativacao nao informado.
    echo.
    pause
    exit /b 1
)

net session >nul 2>&1
if errorlevel 1 (
    echo Elevacao de administrador necessaria. Solicitando UAC...
    powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "Start-Process -FilePath '%~f0' -ArgumentList '%ENROLLMENTCODE%' -Verb RunAs"
    exit /b 0
)

echo.
echo Instalando agente %AGENT_VERSION%...
echo Servidor: %SERVERURL%
echo Log: %LOG%
echo.

msiexec.exe /i "%MSI%" /qn SERVERURL="%SERVERURL%" ENROLLMENTCODE="%ENROLLMENTCODE%" ALLOWINSECUREHTTP=%ALLOWINSECUREHTTP% /l*v "%LOG%"
set "RC=%ERRORLEVEL%"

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
exit /b %RC%