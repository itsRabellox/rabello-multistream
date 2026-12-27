@echo off
setlocal EnableExtensions DisableDelayedExpansion
title Rabello Multistream - instalacao
set "ROOT=%ProgramData%\obs-studio\plugins\rabello-multistream"
set "SOURCE=%~dp0plugin\rabello-multistream"
echo.
echo   RABELLO MULTISTREAM   0.3.0   /   OBS 31+ Windows x64
echo.
echo   Destino: "%ROOT%"
echo   O instalador copia apenas o plugin. Nenhuma conta sera aberta.
echo   Feche o OBS antes de continuar. Extraia o ZIP por completo.
echo.
if not exist "%SOURCE%\bin\64bit\rabello-multistream.dll" goto :missing
if not exist "%SOURCE%\bin\64bit\RabelloHost.exe" goto :missing
if not exist "%SOURCE%\data\locale\pt-BR.ini" goto :missing
if not exist "%SOURCE%\data\locale\en-US.ini" goto :missing
tasklist /FI "IMAGENAME eq obs64.exe" /NH | find /I "obs64.exe" >nul
if not errorlevel 1 goto :running
if exist "%ROOT%" goto :exists
choice /C SN /N /M "   Instalar o Rabello Multistream? [S/N] "
if errorlevel 2 exit /b 0
if errorlevel 1 goto :copy
exit /b 1
:copy
mkdir "%ROOT%\bin\64bit" || goto :failed
mkdir "%ROOT%\data\locale" || goto :failed
copy /B /-Y "%SOURCE%\data\locale\pt-BR.ini" "%ROOT%\data\locale\pt-BR.ini" >nul || goto :failed
copy /B /-Y "%SOURCE%\data\locale\en-US.ini" "%ROOT%\data\locale\en-US.ini" >nul || goto :failed
copy /B /-Y "%SOURCE%\bin\64bit\RabelloHost.exe" "%ROOT%\bin\64bit\RabelloHost.exe" >nul || goto :failed
copy /B /-Y "%SOURCE%\bin\64bit\rabello-multistream.dll" "%ROOT%\bin\64bit\rabello-multistream.dll" >nul || goto :failed
echo.
echo   Instalado. Abra o OBS e clique em Ferramentas, Rabello Multistream, Parear painel.
echo   Veja o guia INICIO.html para adicionar o painel no OBS.
pause
exit /b 0
:running
echo   O OBS continua aberto. Feche-o e repita.
goto :end
:missing
echo   Arquivos ausentes. Extraia o ZIP inteiro e confira a pasta plugin.
goto :end
:exists
echo   Esta pasta ja existe. Nada foi substituido.
echo   Se voce instalou a versao 0.1.0 ou 0.2.0, use Atualizar.cmd.
goto :end
:failed
echo   Nao foi possivel concluir. Confira a permissao na pasta de destino.
echo   Consulte INICIO.html para instalacao manual ou limpeza de copia parcial.
:end
pause
exit /b 1
