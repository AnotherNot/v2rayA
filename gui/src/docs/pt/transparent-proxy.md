# Proxy transparente

Com o proxy transparente ativado, o tráfego chega ao núcleo sem nenhuma configuração nos aplicativos; o tráfego abrangido depende da implementação. **Configurações → Proxy transparente/Proxy do sistema** ativa o recurso e seleciona a política de divisão; a configuração abaixo seleciona a implementação.

## Políticas

| Política                    | Tráfego pelo proxy                                                                                                                                                                                                    |
| --------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Não dividir                 | tudo                                                                                                                                                                                                                  |
| Proxy exceto allowlist     | tudo, exceto domínios e endereços do allowlist (`geosite:cn`, `geoip:cn`) e endereços privados; sites fora do allowlist, Google e endereços de Hong Kong e Macau passam pelo proxy mesmo quando uma regra do allowlist corresponde |
| Proxy apenas para blocklist | os domínios do conjunto blocklist (`gfw` e `greatfire` do arquivo de Loyalsoldier) e as faixas de endereços do Telegram; execute **Atualizar dados de blocklist** primeiro, pois o modo é recusado sem o arquivo |
| Igual ao da porta de regras | o modo da porta de regras, incluindo RoutingA                                                                                                                                                                         |

## Implementações

| Implementação    | Plataformas                                                        | Observações                                                                                                              |
| ---------------- | ------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------ |
| `redirect`       | Linux                                                              | `REDIRECT` do iptables/nftables; apenas TCP, além de DNS na porta 53 redirecionado ao módulo DNS do núcleo (porta 52353) no modo *serviço e interceptação* |
| `tproxy`         | Linux                                                              | `TPROXY` do iptables/nftables; TCP e UDP                                                                                 |
| `tun`            | Linux, Windows, macOS                                              | o núcleo abre um dispositivo TUN; TCP e UDP; exclui o v2rayA e o próprio núcleo automaticamente                          |
| Proxy do sistema | Windows; Linux e macOS quando não é executado como root (`--lite`) | configura o proxy do ambiente gráfico (GNOME e KDE no Linux); abrange apenas os aplicativos que as respeitam             |

`redirect` e `tproxy` exigem root e `iptables` ou `nftables`; `tun` exige `/dev/net/tun` e `ip` no Linux e privilégios de administrador no Windows e no macOS.

**Prefixos de interfaces excluídos** mantém o tráfego que chega pelas interfaces indicadas (bridges do Docker, túneis VPN; `docker*`, `veth*`, `wg*`, `ppp*` por padrão) fora de `redirect` e `tproxy`; o DNS dessas interfaces só é interceptado no modo *serviço e interceptação*.

`--redirect-respect-bound-device` (Linux) deixa as conexões TCP vinculadas a uma interface com `SO_BINDTODEVICE` fora do `redirect`: as verificações de conectividade do NetworkManager são conexões desse tipo e, redirecionadas, informam uma conexão limitada e mantêm os aplicativos offline. Desligado por padrão. Quando ligado, o serviço marca esses sockets com `0x80` por cgroup BPF; isso requer kernel 5.14 ou mais recente e cgroup v2, e sem eles o `redirect` não inicia.

## TUN

O núcleo cria o dispositivo TUN e atribui seu endereço. Com **Rota automática** ativada, o v2rayA instala as rotas e, no modo *serviço e interceptação*, direciona o resolvedor do sistema para o núcleo; com ela desativada, os scripts de configuração e remoção em **Configurar script de rota** fazem isso.

Nunca entram no TUN: as conexões do próprio núcleo, a saída `direct` e as consultas do módulo DNS aos servidores upstream (por marca de socket no Linux, por vinculação à interface física no Windows e no macOS). O v2rayA e o núcleo são sempre excluídos; **Processos excluídos do TUN** exclui outros pelo nome do executável, um por linha, para conexões cujo processo responsável pode ser identificado; no modo *serviço e interceptação*, o DNS desses processos ainda vai para o módulo DNS do núcleo. Rotas mais específicas que a padrão (redes conectadas, rotas estáticas) também não passam pelo TUN.

No modo *serviço e interceptação*, o DNS sem criptografia na porta 53 que chega ao TUN é respondido pelo módulo DNS do núcleo de acordo com as regras de DNS; o DNS criptografado não é interceptado. Nesse caso, no Windows, o resolvedor do sistema é direcionado para o gateway do TUN; no macOS, para o serviço do núcleo que escuta em `127.0.0.1`, que precisa da porta 53 livre.

Nos outros dois modos o TUN não monta esse relay e o resolvedor do sistema não é alterado em nenhuma das duas plataformas; uma consulta que ainda chegar sai direto do dispositivo. O mesmo vale com a **Rota automática** desligada e o script de rota no comando da rede: o v2rayA não muda a configuração do resolvedor, então o DNS também cabe ao script.

Limitação conhecida: no Windows e no macOS, um aplicativo que consulta diretamente um resolvedor da rede local ainda não passa pelo TUN.

## DNS

**Configurações → Configurações de DNS** contém o modo do DNS e as regras que o módulo DNS do núcleo segue.

| Modo                  | Módulo DNS | Consultas do sistema                                                       |
| --------------------- | ---------- | ------------------------------------------------------------------------- |
| Desligado             | não roda   | não são alteradas                                                          |
| Somente serviço       | roda       | não são alteradas: o resolvedor, as regras de DNS do firewall e o relay da TUN ficam como estão |
| Serviço e interceptação | roda      | são direcionadas a ele: o resolvedor é reapontado e a porta 53 é desviada   |

O modo responde a duas perguntas que antes se confundiam: se o módulo roda e se as consultas do sistema vão para ele — e o modo *somente serviço* responde de forma diferente às duas. *Desligado* e *somente serviço* deixam o TCP/UDP simples na porta 53 passar em `redirect`, `tproxy` e no proxy do sistema, e o `tun` o envia direto para fora; o DNS criptografado nunca vai para o módulo, então não há motivo para abdicar da interceptação por causa dele. Escolha *somente serviço* quando outro programa já aponta o DNS para o v2rayA, e *desligado* quando nada deve responder DNS por você.

**Configurações → Configurações de DNS** contém as regras que o módulo DNS do núcleo segue: qual servidor upstream responde por quais domínios e se a consulta sai diretamente. Os padrões enviam nomes privados para `127.0.0.1:53` (`localhost`, que precisa de um resolvedor escutando ali) e todo o resto para `1.0.0.1` pelo proxy. Uma saída `direct` consulta diretamente; qualquer outro valor envia a consulta pela entrada SOCKS local, de modo que ela é roteada como tráfego SOCKS. A regra com uma lista de domínios vazia responde por todos os domínios que nenhuma outra regra indica. Um servidor upstream é um endereço (`8.8.8.8`, `dns.google`), `tcp://host`, `tls://host` para DNS sobre TLS ou `https://host/dns-query` para DNS sobre HTTPS; DNS sobre QUIC não é suportado e é recusado ao salvar. O botão **Categorias geográficas** de uma regra abre o seletor de categorias e acrescenta uma entrada `geosite:<tag>` de `geosite.dat` em uma nova linha; digitar manualmente continua disponível. Aqui só são aceitas tags `geosite:` sem atributos de `geosite.dat`, porque o módulo DNS não expande arquivos `ext:` nem atributos `@`.

*Desligado* esconde as regras e as mantém: nada as leria de qualquer forma, e apagá-las faria com que religar o modousse uma configuração diferente.

Salvar grava as regras e o modo em duas requisições, e a caixa de diálogo informa qual delas o serviço aceitou. Uma recusa depois de as regras terem sido gravadas é dita como tal, para que a nova tentativa envie apenas o que falta.

### Modo de fallback do DNS

**Configurações → Configurações de DNS → Modo de fallback do DNS** controla se o módulo DNS pode usar DNS público quando o resolvedor do sistema está inutilizável. A configuração é salva separadamente do modo DNS e também rege a inicialização e o resolvedor direto, por isso fica visível mesmo com o módulo DNS desligado.

- **DNS do sistema, depois DNS público** (padrão): o DNS do sistema é tentado primeiro. O DNS público só é consultado quando todas as tentativas de DNS do sistema falham no nível de transporte — tempo esgotado, erro de discagem ou conexão recusada. Qualquer resposta de DNS interrompe a resolução e nunca consulta o DNS público, incluindo NXDOMAIN, NODATA ou resposta vazia, SERVFAIL/REFUSED e respostas inutilizáveis de loopback ou não especificadas. A lista pública de fallback usa Alibaba (`223.5.5.5`, `223.6.6.6`), Tencent (`119.29.29.29`), Google (`8.8.8.8`, `8.8.4.4`), Cloudflare (`1.1.1.1`, `1.0.0.1`), Quad9 (`9.9.9.9`) e OpenDNS (`208.67.222.222`), com os equivalentes IPv6.
- **Somente DNS do sistema**: apenas o DNS do sistema e os upstreams diretos configurados são usados; o DNS público nunca é contatado.

Riscos e escolhas:

- Em **DNS do sistema, depois DNS público**, se o DNS do sistema estiver quebrado ou inacessível, os nomes de host em inicialização ou consulta são enviados a provedores de DNS público de terceiros e ficam visíveis para eles. Respostas DNS válidas — NXDOMAIN, NODATA, SERVFAIL, REFUSED e respostas vazias ou inutilizáveis — não disparam consultas públicas.
- Em **Somente DNS do sistema**, nenhum DNS público de terceiros é contatado, mas quando o DNS do sistema está indisponível ou bloqueado, ou retorna respostas inutilizáveis ou negativas, a inicialização de nomes de host dos upstreams pode falhar e a inicialização do módulo DNS ou a resolução pelos upstreams pode degradar.

O padrão é **DNS do sistema, depois DNS público** por compatibilidade com versões anteriores; altere em **Configurações → Configurações de DNS**. Mudar o modo de fallback não altera as regras de DNS. As regras padrão de DNS enviam nomes privados para `localhost` e todo o resto para `1.0.0.1` pelo proxy — essa é uma regra separada, visível e editável que envia consultas não privadas à Cloudflare pelo proxy. Edite ou substitua as regras para usar outros servidores DNS; o modo de fallback não as afeta.

Quando `/etc/resolv.conf` não existe, o v2rayA não o cria nem grava nele um nameserver público fixo (`223.6.6.6`). No modo de interceptação o v2rayA grava apenas o próprio listener e, conforme o caso, o fallback de resolvedor salvo/sistema/configurado; o DNS do sistema continua sendo a origem dos servidores de bootstrap.

Orientação prática: escolha **Somente DNS do sistema** quando consultas a DNS de terceiros não são permitidas e o DNS do sistema funciona ou você configurou DNS direto; escolha **DNS do sistema, depois DNS público** quando o DNS do sistema pode estar quebrado ou bloqueado e a inicialização de nomes de host dos upstreams é necessária.

## Compartilhamento com a rede local

**Compartilhamento de portas** faz as entradas SOCKS, HTTP e personalizadas escutarem em todas as interfaces em vez de `127.0.0.1`, para que outros dispositivos possam usar esta máquina como proxy; a porta da API permanece no loopback. Para rotear o tráfego desses dispositivos também pelo proxy transparente, use `redirect`, `tproxy` ou `tun`, ative **Encaminhamento de IP**, mantenha a interface pela qual o tráfego chega fora dos prefixos excluídos e direcione o gateway padrão dos dispositivos para esta máquina; os modos de proxy do sistema não podem fazer isso.

**Encaminhamento de IP** (Configurações → Proxy) grava `net.ipv4.ip_forward = 1` no kernel Linux (e o encaminhamento IPv6 junto; macOS/BSD usam `net.inet.ip.forwarding`). Sem o encaminhamento, o kernel descarta pacotes destinados a outros hosts, então um gateway não consegue entregar tráfego encaminhado ao proxy transparente. Ele afeta apenas o tráfego encaminhado para outros dispositivos, não as conexões da própria máquina; o v2rayA grava o valor novamente a cada início e ao salvar a configuração, então não depende de ele sobreviver a uma reinicialização.

Exemplo para um roteador Linux com a rede local em `eth0` e o uplink em `eth1`: ative **Compartilhamento de portas** e defina usuário e senha se os dispositivos usam uma porta de proxy; não inclua `eth0` em **Prefixos de interface excluídos** (os padrões são `docker*`, `veth*`, `wg*`, `ppp*`); escolha `tproxy` (TCP e UDP) ou `redirect` (somente TCP) como implementação transparente; ative **Encaminhamento de IP**; e aponte o gateway padrão dos dispositivos para esta máquina. O DNS simples na porta 53 deles é respondido pelo módulo DNS do núcleo no modo de serviço e interceptação; caso contrário, configure o DNS deles para um resolvedor nesta máquina. Faça isso apenas em uma rede que você controla: cada pacote encaminhado é roteado pela política escolhida.
