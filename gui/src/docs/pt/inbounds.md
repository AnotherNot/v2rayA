# Entradas e compartilhamento

Uma entrada é uma porta na qual o núcleo aceita conexões de aplicativos ou de outros dispositivos.

## Entradas integradas

**Configurações → Endereços e portas** define essas entradas; 0 fecha uma entrada de proxy e permite que a porta da API seja escolhida aleatoriamente.

| Entrada           | Padrão     | Roteamento                                                                               |
| ----------------- | ---------- | ---------------------------------------------------------------------------------------- |
| SOCKS5            | desativada | tudo pelo `proxy`                                                                        |
| HTTP              | desativada | tudo pelo `proxy`                                                                        |
| SOCKS5 com regras | `20170`    | o modo da porta de regras                                                                |
| HTTP com regras   | desativada | o modo da porta de regras                                                                |
| VMess com regras  | desativada | uma entrada VMess para outros dispositivos; a página mostra seu link de compartilhamento |
| API               | aleatória  | a API gRPC do próprio núcleo em `127.0.0.1`; o v2rayA a usa para registros, estatísticas e latência |

As entradas de proxy escutam em `127.0.0.1`. **Compartilhamento de portas** (Configurações → Proxy) faz com que escutem em todas as interfaces para que celulares e outras máquinas da rede local possam usá-las, mas somente depois de definir um usuário e uma senha de compartilhamento; sem os dois, as portas ficam no loopback. A porta da API permanece sempre no loopback. Em uma rede na qual você não confia, adicione uma entrada personalizada com nome de usuário e senha para os outros dispositivos e feche as portas SOCKS e HTTP integradas, ou bloqueie-as no firewall.

A porta **API** é a própria API gRPC do núcleo, não a interface web do v2rayA na porta 2017. O v2rayA habilita apenas os serviços de que precisa: `LoggerService` (registros), `StatsService` (tráfego do painel) e `ObservatoryService` (latência dos grupos). O `HandlerService` — API de controle externa do núcleo para adicionar ou remover handlers e saídas — deliberadamente não é exposto: a porta de loopback não tem autenticação, e qualquer coisa que a alcançasse poderia reescrever o roteamento.

## Entradas personalizadas

**Configurações → Portas de entrada personalizadas** adiciona entradas SOCKS ou HTTP com sua própria porta, nome de usuário e senha opcionais e seu próprio roteamento: um grupo de proxy fixo ou regras RoutingA escritas para aquela entrada, com o grupo escolhido como destino quando nenhuma regra corresponder (`default:` é ignorado ali). Assim, duas entradas personalizadas podem enviar tráfego para dois grupos diferentes, e uma entrada cujas regras terminam em `network(tcp, udp) -> direct` não usa o proxy para nenhum aplicativo configurado para usá-la.

A tag é o nome da entrada na configuração do núcleo e nas condições `inboundTag(...)`.

### Exemplo: uma porta SOCKS autenticada para a rede local

| Campo | Valor |
| --- | --- |
| Tag | `lan-socks` |
| Protocolo | SOCKS |
| Porta | `10808` |
| Grupo de proxy | `proxy` |
| Modo de vínculo | Seleção direta |
| Usuário / Senha | `lan` / `change-me` |

O endereço de escuta depende de duas coisas: **Compartilhamento de portas** (Configurações → Proxy) precisa estar ativo, e a própria entrada personalizada precisa ter usuário e senha. Com ambos, ela escuta em `0.0.0.0:10808` e exige suas próprias credenciais; faltando qualquer um, fica em `127.0.0.1:10808`. O usuário e a senha do Compartilhamento de portas protegem as entradas SOCKS e HTTP integradas; esta porta usa as credenciais do próprio formulário. O grupo precisa ter pelo menos um membro conectado.

### Exemplo: uma entrada com regras próprias

| Campo | Valor |
| --- | --- |
| Tag | `work-rules` |
| Protocolo | HTTP |
| Porta | `10809` |
| Grupo de proxy | `work` |
| Modo de vínculo | Regras RoutingA |
| Usuário / Senha | vazio |

```
domain(geosite:category-ads-all) -> block
domain(domain: corp.example) -> proxy
network(tcp, udp) -> direct
```

Estas regras aplicam-se apenas a `work-rules`; um `inboundTag(...)` explícito dentro de uma regra substitui esse escopo. Linhas `default:` e `outbound:` são ignoradas: o tráfego que nenhuma regra corresponde vai para o grupo escolhido no formulário (`work`), e o `network(tcp, udp) -> direct` final vence essa alternativa para tudo o que não correspondeu antes — remova-o para enviar o restante a `work`. Sem credenciais, a porta fica no loopback mesmo com o Compartilhamento de portas ativo, o que serve para um aplicativo na mesma máquina. Se o grupo `work` não tiver membro conectado, a regra de fallback é ignorada.

## Docker e mapeamento de portas

Em um contêiner iniciado com `--network=host`, as entradas e o proxy transparente atuam no host. Com a rede em modo bridge, publique a porta 2017 e as portas de entrada que você usa e ative Compartilhamento de portas e defina o usuário e a senha dele para que escutem nas interfaces do contêiner; nesse caso, o proxy transparente vê apenas o contêiner. O v2rayA não consegue determinar se uma porta mapeada está livre no host.
