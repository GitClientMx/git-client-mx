@echo off
rem Ondertekent een of meer Windows-bestanden met Authenticode, met het certificaat op de kaart van Certum.
rem build/release/windows.sh zet SIGNTOOL, SIGN_SHA1 en SIGN_TIMESTAMP_URL en roept dit aan voor de exe's;
rem NSIS roept het aan voor de uninstaller en de installer (!uninstfinalize en !finalize in project.nsi).
rem De pincode van de kaart vraagt het venster van Certum zelf; een fout (verkeerde pincode, geen kaart)
rem geeft een andere exitcode dan 0, en dan stopt makensis.
if "%SIGNTOOL%"=="" goto missing
if "%SIGN_SHA1%"=="" goto missing
if "%SIGN_TIMESTAMP_URL%"=="" set SIGN_TIMESTAMP_URL=http://time.certum.pl
"%SIGNTOOL%" sign /sha1 %SIGN_SHA1% /fd sha256 /tr %SIGN_TIMESTAMP_URL% /td sha256 /d "Git Client MX" %*
exit /b %ERRORLEVEL%

:missing
echo sign.cmd: SIGNTOOL en SIGN_SHA1 ontbreken; start build/release/windows.sh. 1>&2
exit /b 1
