@echo off
chcp 65001 > nul
:: 65001 - UTF-8
::
:: UniConnect 2.0.0: самонастраивающаяся стратегия (Zapret 2.x, zapret-auto.lua).
:: Для каждого сайта по очереди пробуются несколько тактик (оркестратор circular):
:: 3 неудачи (RST, повторы, редирект DPI) - для этого сайта включается следующая
:: тактика, без перезапуска winws и без влияния на уже открывшиеся сайты.
:: Тактики идут от самой совместимой к самой агрессивной, последняя помечена final.

cd /d "%~dp0"
call service.bat status_zapret
call service.bat check_updates
call service.bat load_game_filter
call service.bat load_youtube_ws
call service.bat load_user_lists
echo:

set "BIN=%~dp0bin\"
set "LISTS=%~dp0lists\"
set "LUA=%~dp0lua\"
cd /d %BIN%

start "zapret: %~n0" /min "%BIN%winws2.exe" --wf-tcp-out=80,443,2053,2083,2087,2096,8443,%GameFilterTCP% --wf-udp-out=443,19294-19344,50000-50100,%GameFilterUDP% %YoutubeWSOptions% ^

--lua-init=@"%LUA%blobs.lua" ^
--lua-init=@"%LUA%zapret-lib.lua" ^
--lua-init=@"%LUA%zapret-antidpi.lua" ^
--lua-init=@"%LUA%zapret-auto.lua" ^

--template=i ^
--ipset-exclude="%LISTS%ipset-exclude.txt" --ipset-exclude="%LISTS%ipset-exclude-user.txt" ^
--new ^

--template=h ^
--hostlist-exclude="%LISTS%list-exclude.txt" --hostlist-exclude="%LISTS%list-exclude-user.txt" ^
--import=i ^
--new ^

%YoutubeWSProfile% ^
--name="Domain Quic" ^
--filter-udp=443 ^
--hostlist="%LISTS%list-general.txt"         --hostlist="%LISTS%list-general-user.txt" ^
--import=h ^
--payload=quic_initial ^
--lua-desync=fake:blob=quic_google:repeats=6 ^
--lua-desync=fake:blob=quic_gv3:repeats=1 ^
--new ^

--name="Discord Voice" ^
--filter-udp=19294-19344,50000-50100 ^
--filter-l7=discord,stun ^
--out-range=a ^
--payload=discord_ip_discovery,stun ^
--lua-desync=fake:blob=discord_ip:repeats=4 ^
--lua-desync=fake:blob=discord_ip2:repeats=2 ^
--lua-desync=fake:blob=ACTIVE_DISCORD:repeats=4 ^
--out-range=-n4 ^
--payload=unknown ^
--lua-desync=fake:blob=ACTIVE_DISCORD:repeats=6 ^
--lua-desync=fake:blob=quic_google2:repeats=2 ^
--new ^

--name="Discord Media" ^
--filter-tcp=2053,2083,2087,2096,8443 ^
--hostlist-domains=discord.media ^
--out-range=-s34228 ^
--in-range=-s5556 ^
--lua-desync=circular:fails=3:time=60:retrans=3 ^
--in-range=x ^
--payload=tls_client_hello ^
--lua-desync=fake:blob=tls_google:tcp_ts=-600000:repeats=8:strategy=1 ^
--lua-desync=multisplit:pos=1:seqovl=681:seqovl_pattern=tls_google:ip_id=zero:strategy=1 ^
--lua-desync=fake:blob=tls_google2:tcp_ts=-600000:repeats=6:strategy=2 ^
--lua-desync=multidisorder_legacy:pos=1,midsld-1:ip_id=zero:strategy=2:final ^
--new ^

--name="Youtube" ^
--filter-tcp=443 ^
--hostlist="%LISTS%list-google.txt" ^
--out-range=-s34228 ^
--in-range=-s5556 ^
--lua-desync=circular:fails=3:time=60:retrans=3 ^
--in-range=x ^
--payload=tls_client_hello ^
--lua-desync=hostfakesplit:host=www.google.com:midhost=midsld:tcp_ts=-600000:ip_id=zero:strategy=1 ^
--lua-desync=fake:blob=zeros1024:tcp_ts=-600000:ip_id=zero:repeats=8:strategy=2 ^
--lua-desync=multisplit:pos=1:seqovl=568:seqovl_pattern=tls_google2:ip_id=zero:strategy=2 ^
--lua-desync=tls_client_hello_clone:blob=yt_clone:fallback=tls_google:sni_del:sni_first=www.google.com:strategy=3 ^
--lua-desync=fake:blob=yt_clone:tcp_ts=-600000:ip_id=zero:repeats=6:strategy=3 ^
--lua-desync=multidisorder_legacy:pos=1,midsld-1:ip_id=zero:strategy=3:final ^
--new ^

--name="Domain TLS" ^
--filter-tcp=80,443 ^
--hostlist="%LISTS%list-general.txt"         --hostlist="%LISTS%list-general-user.txt" ^
--import=h ^
--out-range=-s34228 ^
--in-range=-s5556 ^
--lua-desync=circular:fails=3:time=60:retrans=3 ^
--in-range=x ^
--payload=tls_client_hello ^
--lua-desync=fake:blob=tls_sferum:tcp_ts=-600000:repeats=4:strategy=1 ^
--lua-desync=multisplit:pos=1:seqovl=568:seqovl_pattern=tls_4pda:ip_id=zero:strategy=1 ^
--lua-desync=tls_client_hello_clone:blob=dom_clone:sni_del_ext:strategy=2 ^
--lua-desync=fake:blob=dom_clone:tcp_ts=-600000:repeats=4:strategy=2:optional ^
--payload=http_req ^
--lua-desync=fake:blob=tls_sferum:tcp_ts=-600000:repeats=2:strategy=2 ^
--lua-desync=multisplit:pos=1:seqovl=568:seqovl_pattern=tls_4pda:ip_id=zero:strategy=2 ^
--payload=tls_client_hello,http_req ^
--lua-desync=multidisorder_legacy:pos=1,midsld-1:ip_id=zero:strategy=3:final ^
--new ^

--name="IP Quic" ^
--filter-udp=443 ^
--ipset="%LISTS%ipset-all.txt" ^
--import=h ^
--payload=quic_initial ^
--lua-desync=fake:blob=quic_google:repeats=8 ^
--lua-desync=fake:blob=quic_gv3:repeats=2 ^
--new ^

--name="IP TLS" ^
--filter-tcp=80,443,8443 ^
--ipset="%LISTS%ipset-all.txt" ^
--import=h ^
--out-range=-s34228 ^
--in-range=-s5556 ^
--lua-desync=circular:fails=3:time=60:retrans=3 ^
--in-range=x ^
--payload=tls_client_hello ^
--lua-desync=fake:blob=tls_sferum:tcp_ts=-600000:repeats=4:strategy=1 ^
--lua-desync=multisplit:pos=1:seqovl=568:seqovl_pattern=tls_4pda:ip_id=zero:strategy=1 ^
--lua-desync=tls_client_hello_clone:blob=ip_clone:sni_del_ext:strategy=2 ^
--lua-desync=fake:blob=ip_clone:tcp_ts=-600000:repeats=4:strategy=2:optional ^
--payload=http_req ^
--lua-desync=fake:blob=tls_sferum:tcp_ts=-600000:repeats=2:strategy=2 ^
--lua-desync=multisplit:pos=1:seqovl=568:seqovl_pattern=tls_4pda:ip_id=zero:strategy=2 ^
--payload=tls_client_hello,http_req ^
--lua-desync=multidisorder_legacy:pos=1,midsld-1:ip_id=zero:strategy=3:final ^
--new ^

--name="GameFilter TCP" ^
--filter-tcp=%GameFilterTCP% ^
--ipset="%LISTS%ipset-all.txt" ^
--import=i ^
--out-range=-n3 ^
--payload=all ^
--lua-desync=multisplit:pos=1:seqovl=568:seqovl_pattern=tls_4pda:payload=all ^
--new ^

--name="GameFilter UDP" ^
--filter-udp=%GameFilterUDP% ^
--ipset="%LISTS%ipset-all.txt" ^
--import=i ^
--out-range=-n2 ^
--payload=all ^
--lua-desync=fake:blob=ACTIVE_GAME:repeats=12:payload=all
