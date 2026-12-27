@echo off
setlocal EnableExtensions DisableDelayedExpansion
title Rabello Multistream - atualizacao
set "ROOT=%ProgramData%\obs-studio\plugins\rabello-multistream\bin\64bit"
set "SRC=%~dp0plugin\rabello-multistream\bin\64bit"
set "STAGE=%ROOT%\RabelloHost-%RANDOM%-%RANDOM%.tmp"
echo.
echo   RABELLO MULTISTREAM   0.1.0 ou 0.2.0 para 0.3.0   /   Windows x64
echo.
echo   Feche o OBS e extraia o ZIP inteiro antes de continuar.
echo   O assistente troca apenas RabelloHost.exe em "%ROOT%".
echo   O painel, o pareamento e as configuracoes pessoais serao mantidos.
echo.
if not exist "%ROOT%\RabelloHost.exe" goto :absent
if not exist "%ROOT%\rabello-multistream.dll" goto :absent
if not exist "%SRC%\RabelloHost.exe" goto :source
if not exist "%SRC%\rabello-multistream.dll" goto :source
tasklist /FI "IMAGENAME eq obs64.exe" /NH | find /I "obs64.exe" >nul
if not errorlevel 1 goto :running
tasklist /FI "IMAGENAME eq RabelloHost.exe" /NH | find /I "RabelloHost.exe" >nul
if not errorlevel 1 goto :running
fc /b "%ROOT%\rabello-multistream.dll" "%SRC%\rabello-multistream.dll" >nul
if errorlevel 1 goto :different
fc /b "%ROOT%\RabelloHost.exe" "%SRC%\RabelloHost.exe" >nul
if not errorlevel 1 goto :current
certutil -hashfile "%ROOT%\RabelloHost.exe" SHA256 | find /i "e96975664689bdb18221500df219101d941f5ed68e971bb164b977ad9c33b309" >nul
if not errorlevel 1 goto :confirm
certutil -hashfile "%ROOT%\RabelloHost.exe" SHA256 | find /i "1872d2e7c9ea51033445026fbc45467b6e9ac8a59e6ce321cf37a503b8e47607" >nul
if errorlevel 1 goto :different
:confirm
choice /C SN /N /M "   Atualizar para 0.3.0? [S/N] "
if errorlevel 2 exit /b 0
if errorlevel 1 goto :update
exit /b 1
:update
if exist "%STAGE%" goto :failed
copy /b /-Y "%SRC%\RabelloHost.exe" "%STAGE%" >nul || goto :failed
fc /b "%SRC%\RabelloHost.exe" "%STAGE%" >nul
if errorlevel 1 goto :partial
move /Y "%STAGE%" "%ROOT%\RabelloHost.exe" >nul || goto :partial
:current
echo   Versao 0.3.0 instalada. Abra o OBS e clique em Ajustes no Rabello.
echo   Em Atualizacoes, configure a leitura do GitHub para as proximas versoes.
pause
exit /b 0
:partial
if exist "%STAGE%" del "%STAGE%"
:failed
echo   Nao foi possivel substituir o auxiliar. Confira as permissoes e o guia INICIO.html.
goto :end
:absent
echo   Instalacao anterior nao encontrada. Para instalar, use Instalar.cmd.
goto :end
:source
echo   Faltam arquivos no pacote. Extraia o ZIP inteiro.
goto :end
:running
echo   Feche o OBS, espere alguns segundos e tente de novo.
goto :end
:different
echo   A versao anterior nao pode ser confirmada. Nada foi trocado.
echo   Veja a alternativa de atualizacao no guia INICIO.html.
:end
pause
exit /b 1
