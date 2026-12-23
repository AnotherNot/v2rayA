# Regras de roteamento

RoutingA é a linguagem de regras do v2rayA. **Configurações → RoutingA** abre o editor; as regras se aplicam às entradas com regras (SOCKS5/HTTP com regras) quando seu modo é RoutingA e ao proxy transparente quando sua política é _Igual ao da porta de regras_. Uma entrada personalizada vinculada ao RoutingA tem seu próprio texto de regras, veja abaixo.

## Sintaxe

Uma regra por linha: condições, unidas por `&&`, seguidas de `->` e uma saída. As regras são avaliadas de cima para baixo e a primeira correspondência prevalece, enquanto entradas dentro de uma mesma condição são alternativas (OU): `domain(full: a.com, domain: b.org)` corresponde a qualquer um dos dois hosts. `default:` indica a saída para tudo que não corresponder a nenhuma regra; o v2rayA sempre o coloca por último como regra geral, independentemente de onde a linha apareça no texto. Sem uma linha `default:`, o tráfego sem correspondência vai para o primeiro grupo proxy (normalmente `proxy`). Uma linha que começa com `#` é um comentário. O v2rayA coloca algumas regras próprias antes das demais: os endereços dos servidores proxy e o serviço de notificações push da Apple usam conexão direta, e uma condição `inboundTag(...)` substitui o escopo de entradas habitual da regra.

```
default: proxy
domain(geosite:category-ads-all) -> block
domain(geosite:cn) -> direct
ip(geoip:private, geoip:cn) -> direct
```

A correspondência de domínio é feita sobre o nome do host: `domain:` corresponde ao domínio e aos seus subdomínios, `full:` corresponde a um único host exato, `contains:` e um valor sem prefixo correspondem a um trecho literal em qualquer posição do nome do host, e `regexp:` usa a sintaxe RE2 do Go com correspondência parcial (sem âncora) — ancore como `(^|\.)example\.com$` para corresponder ao domínio e aos subdomínios; `.*\.example\.net` não corresponde ao domínio raiz `example.net`.

| Condição          | Corresponde a                                                                                                                                                                                                                  |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `domain(...)`     | `domain:` o domínio e seus subdomínios, `full:` o host exato, `contains:` ou valor sem prefixo um trecho literal, `regexp:` um padrão RE2, `geosite:<category>`, `ext:"file.dat:tag"`; várias entradas são OU |
| `ip(...)`         | um endereço, um CIDR (coloque IPv6 entre aspas: `ip("2001:db8::/32")`), `geoip:<code>`, `ext:"file.dat:tag"`                                                                                                                   |
| `port(...)`       | portas e intervalos de destino, `port(80, 443, 1000-2000)`                                                                                                                                                                     |
| `sourcePort(...)` | portas de origem                                                                                                                                                                                                               |
| `network(...)`    | `tcp`, `udp`                                                                                                                                                                                                                   |
| `protocol(...)`   | protocolo identificado pela inspeção: `http`, `tls`, `quic`, `bittorrent` (exige **Inspeção de tráfego** ativada)                                                                                                              |
| `source(...)`     | endereços e CIDRs de origem                                                                                                                                                                                                    |
| `inboundTag(...)` | a entrada pela qual a conexão chegou                                                                                                                                                                                           |

## Saídas

`proxy`, `direct` e `block` são integradas. Qualquer outro grupo de proxy é uma saída com seu próprio nome assim que tem um membro conectado; caso contrário, as regras não podem ser aplicadas. Os nomes dos grupos diferenciam maiúsculas de minúsculas e aparecem exatamente como foram salvos; o formulário do RoutingA lista todos os grupos, mas um grupo sem servidores conectados ou com nome legado inválido não pode ser selecionado, e salvar regras que referenciam esse grupo ou uma saída inexistente é recusado. Um grupo referenciado por `default:` ou por uma regra não pode ser excluído. Um servidor SOCKS ou HTTP externo ao v2rayA é declarado uma vez e usado como um grupo (um arquivo `ext:` fica no diretório de dados de regras):

```
outbound: office = socks(address: 192.168.1.10, port: 1080)
outbound: gateway = http(address: 10.0.0.1, port: 8080, user: 'name', pass: 'secret')
domain(domain: corp.example) -> office
```

## Categorias

As categorias `geosite:` vêm do [domain-list-community](https://github.com/v2fly/domain-list-community) do v2fly, e os códigos `geoip:`, do [v2fly/geoip](https://github.com/v2fly/geoip); o v2rayA baixa os arquivos que faltam na primeira inicialização, mas um pacote pode fornecer sua própria compilação. Usados com frequência: `geosite:cn`, `geosite:geolocation-!cn`, `geosite:category-ai-!cn`, `geosite:private`, `geosite:category-ads-all`, `geosite:greatfire`, `geosite:netflix`, `geosite:youtube`, `geosite:telegram`, `geosite:openai`; `geoip:cn`, `geoip:private` e os códigos de países. O `!` em nomes como `geosite:geolocation-!cn` e `geosite:category-ai-!cn` faz parte do nome da categoria, não é negação. Um atributo restringe uma categoria: `geosite:apple@cn`, `geosite:category-games@cn`.

Nomes que existem apenas nas compilações de Loyalsoldier (`gfw`, `apple-cn`, `google-cn`, `geoip:telegram`) não estão nesses arquivos; o núcleo os recusa com `illegal domain rule` ou `illegal ip rule`. **Atualizar dados de blocklist** baixa essa compilação (de `v2rayA/dist-v2ray-rules-dat`) como `LoyalsoldierSite.dat`, e as regras podem então usá-la como `domain(ext:"LoyalsoldierSite.dat:gfw")`.

## Seletor de categorias

O editor inclui um seletor de categorias que percorre os arquivos geográficos desta máquina e monta as expressões `geosite:`, `geoip:` ou `ext:` para você. Clicar em uma categoria a mostra e a marca para inserção, e sua caixa de seleção marca ou desmarca; as categorias marcadas aparecem como chips removíveis com uma contagem, e **Limpar** esvazia a seleção. As seleções sobrevivem à paginação, à pesquisa e à troca de arquivo, mantêm a ordem em que foram marcadas e cada categoria guarda seus próprios atributos. Trocar de categoria reinicia o filtro e alterar atributos atualiza apenas a expressão marcada dessa categoria. No modo de lista, o botão em uma condição `domain(...)` lista as categorias de sites (`geosite.dat`, `LoyalsoldierSite.dat`) e acrescenta as expressões escolhidas, separadas por vírgula, aos argumentos da condição; em uma condição `ip(...)` ele lista as categorias de IP (`geoip.dat`) e faz o mesmo. No modo de texto, o botão **Categorias geográficas** no cabeçalho abre o mesmo seletor com abas Sites/IP e insere as expressões separadas por vírgula na posição do cursor.

O seletor de arquivos oferece um conjunto fixo: `geosite.dat` e `LoyalsoldierSite.dat` para domínios, e `geoip.dat` para endereços IP. Categorias de `LoyalsoldierSite.dat` são inseridas como `ext:"LoyalsoldierSite.dat:gfw"` (com atributos, `ext:"LoyalsoldierSite.dat:apple@cn"`), pois esses nomes não estão em `geosite.dat`.

É possível pesquisar nomes de categorias; arquivos de sites também aceitam pesquisa por texto de domínio (pelo menos dois caracteres; os resultados são agrupados por domínio e listam as categorias que o contêm, e clicar em uma categoria a mostra no painel). Categorias, entradas e resultados de domínios são carregados página a página com **Carregar mais**. O painel mostra o tipo da entrada quando o arquivo o registra (subtrecho, domínio, domínio completo ou regex) e os atributos presentes na categoria. Clicar em um ou mais atributos restringe o painel às entradas que têm todos eles (AND): `geosite:google@cn` exige `cn`, e `geosite:google@cn@ads` exige ambos. As chaves de atributo são minúsculas e separadas por `@`. O `!` em um nome de geosite como `geolocation-!cn` ou `category-ai-!cn` é parte literal do nome da categoria; em um código `geoip:`, um `!` inicial é o prefixo de correspondência inversa do núcleo e não faz parte do nome.

O seletor apenas lê os arquivos do diretório de dados; não os baixa nem os substitui. Um núcleo em execução mantém a cópia carregada na inicialização, então, após alterar um arquivo, reinicie o núcleo (salvar regras recarrega um núcleo em execução) antes de esperar que as regras e o núcleo concordem. Um arquivo ausente ou ilegível aparece com seu erro e sua pesquisa fica desativada. **Atualizar dados de blocklist** continua sendo o caminho de download do `LoyalsoldierSite.dat`.

**Configurações → Ativos geográficos** lista os três arquivos com o estado disponível, ausente ou ilegível, tamanho, data de modificação, contagem de categorias e entradas, e as versões local e remota quando o serviço as informa. Ali você pode atualizar a lista, atualizar ou excluir `LoyalsoldierSite.dat` (a mesma atualização de blocklist da linha de configurações, incluindo um link personalizado) e abrir este seletor de categorias para copiar uma expressão. O serviço não tem ação de atualização para `geosite.dat` e `geoip.dat`: eles são baixados na inicialização quando ausentes ou instalados com o pacote.

Limites atuais: o seletor oferece apenas `geosite.dat`, `LoyalsoldierSite.dat` e `geoip.dat` (outros arquivos precisam ser escritos à mão como regras `ext:`); o seletor não consulta qual CIDR contém um endereço; e salvar regras valida nomes de arquivo e de tag, não chaves de atributo, então um atributo digitado à mão que o arquivo não tem é salvo mas não corresponde a nenhuma entrada.

## O editor

O modo de lista edita cada regra com um formulário; o modo de texto mostra números de linha, realce de sintaxe e uma verificação por linha. A referência ao lado do editor insere exemplos na posição do cursor, e sua seção **Modelos** contém conjuntos completos de regras para as políticas comuns: insira um antes de suas próprias regras ou substitua todo o conjunto de regras por ele. As regras são importadas e exportadas como um arquivo de texto.

O modelo para a Rússia encaminha `geosite:category-ru` diretamente, exceto pelos domínios de exceção listados antes dessa regra; todo o restante usa o proxy. Ele é uma cópia incorporada do [routinga-russia](https://github.com/wywywywycloud/routinga-russia), não uma lista atualizada automaticamente, e requer um `geosite.dat` com `category-ru`.

Os endereços IP russos (`geoip:ru`) e os nomes e endereços IP privados (`geosite:private`, `geoip:private`) também usam conexão direta; as exceções de proxy têm prioridade.

O modelo para o Irã encaminha diretamente os nomes e endereços IP privados (`geosite:private`, `geoip:private`), os domínios iranianos (`geosite:category-ir`) e os endereços IP iranianos (`geoip:ir`); todo o restante usa o proxy. Ele requer um `geosite.dat` com `category-ir`.

Salvar recarrega um núcleo em execução com as novas regras; quando o núcleo as rejeita, o v2rayA restaura as regras anteriores e mostra o erro do núcleo, que indica o texto problemático. Um núcleo parado adota as regras na próxima inicialização.

## Entradas personalizadas

Uma entrada personalizada vinculada ao RoutingA tem seu próprio texto de regras, que se aplica apenas a essa entrada. Ela aceita regras, não definições: linhas `default:` e `outbound:` são ignoradas, e o tráfego que não corresponde a nenhuma regra vai para o grupo escolhido no formulário. Termine o texto com uma regra que abranja tudo, como `network(tcp, udp) -> direct`, para definir por conta própria o roteamento de todo o restante.
