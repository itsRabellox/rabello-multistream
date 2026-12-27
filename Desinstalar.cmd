@echo off
setlocal EnableExtensions DisableDelayedExpansion
title Rabello Multistream - remocao
set "ROOT=%ProgramData%\obs-studio\plugins\rabello-multistream"
echo.
echo   Apenas os arquivos do plugin e do atualizador serao removidos de "%ROOT%".
echo   As configuracoes do usuario e as cenas do OBS serao mantidas.
tasklist /FI "IMAGENAME eq obs64.exe" /NH | find /I "obs64.exe" >nul
if not errorlevel 1 goto :running
tasklist /FI "IMAGENAME eq RabelloAplicar.exe" /NH | find /I "RabelloAplicar.exe" >nul
if not errorlevel 1 goto :running
if not exist "%ROOT%" goto :missing
choice /C SN /N /M "   Remover o Rabello Multistream? [S/N] "
if errorlevel 2 exit /b 0
if errorlevel 1 goto :remove
exit /b 1
:remove
for %%G in ("data\RabelloAplicar.exe" "bin\64bit\rabello-multistream.dll" "bin\64bit\RabelloHost.exe" "data\locale\pt-BR.ini" "data\locale\en-US.ini") do (
 if exist "%ROOT%\%%~G" del "%ROOT%\%%~G"
 if exist "%ROOT%\%%~G" goto :fail
)
for %%G in ("bin\64bit" "data\locale" "bin" "data") do if exist "%ROOT%\%%~G" rd "%ROOT%\%%~G" 2>nul
rd "%ROOT%" 2>nul
echo   Plugin removido. Retire o painel personalizado no OBS.
echo   Veja INICIO.html para apagar o perfil e revogar o acesso, se desejar.
pause
exit /b 0
:running
echo   Feche o OBS antes de remover.
goto :end
:missing
echo   Plugin nao encontrado no destino padrao.
goto :end
:fail
echo   Remocao incompleta. Confira a permissao na pasta de destino.
:end
pause
exit /b 1
