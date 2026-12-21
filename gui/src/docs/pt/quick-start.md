# Início rápido

Esta página no navegador configura o v2rayA e mostra seu estado; o serviço é executado como root (como administrador no Windows; sem privilégios com `--lite`) e inicia o próprio `v2raya_core`.

## Entrar

O serviço escuta em `127.0.0.1:2017` por padrão. A primeira conta registrada é a de administrador; não há outra conta. O registro pede um nome de usuário, uma senha de 12 a 72 bytes e o token de configuração de uso único que o serviço imprime na primeira inicialização; o token também é gravado em `setup-token` no diretório de configuração e removido quando a primeira conta é criada. Para acessar a interface de outra máquina, passe `--address 0.0.0.0:2017` e restrinja o acesso com um firewall ou um proxy reverso TLS antes de se registrar.

Para redefinir uma senha esquecida, use a linha de comando com o serviço parado:

```sh
v2raya --reset-password
```

O mesmo comando também emite um novo token de configuração de uso único quando ainda não há conta.

Execute o comando com a conta e o diretório `--config` usados pelo serviço (também com `--lite` no modo lite); no Windows, o serviço é executado como SYSTEM e seu diretório é diferente do diretório de um usuário com privilégios elevados. Inicie o serviço novamente e registre uma nova conta.

## Importar nós

Na página **Proxies**, **Importar** aceita links de compartilhamento ou uma assinatura: escolha **Link do servidor** para links `vmess://`, `vless://`, `ss://`, `trojan://`, `hysteria2://`, `tuic://`, `juicity://`, `anytls://`, `wireguard://`, `socks5://`, `http://` e `https://`, um por linha, ou uma imagem de código QR; escolha **Endereço da assinatura** para uma assinatura. Links ShadowsocksR são recusados, assim como links Shadowsocks com cifra de fluxo (`rc4-md5`, `aes-*-cfb`, `chacha20-ietf`) ou `none`: o núcleo aceita apenas as cifras AEAD e os métodos 2022-blake3. `allow_insecure` em um link é ignorado: o v2rayA nunca pula a verificação do certificado; para um servidor autoassinado, fixe o SHA-256 do certificado no formulário do nó.

Os links VLESS com TLS preservam o parâmetro `ech` ao importar, editar e compartilhar. Se uma versão anterior importou o nó sem esse parâmetro, atualize a assinatura ou importe novamente o link original.

As assinaturas têm sua própria página, **Assinaturas** (no celular, a documentação passa para o menu da barra superior para abrir espaço). Elas mantêm seus nós agrupados e podem ser atualizadas manualmente ou por agendamento (**Configurações → Atualizar assinaturas automaticamente**). A configuração de modo ao lado determina se a atualização passa pelo proxy.

## Grupos

Os nós são usados por meio de grupos de proxy. O grupo `proxy` sempre existe; outros são criados, configurados e excluídos no botão de grupos da barra superior, o único lugar para isso. Um nó entra em um grupo pelo seu menu, ou selecione vários na página Proxies e escolha o grupo em **Adicionar ao grupo de proxy**. Um grupo com vários membros conectados usa o de menor latência medida (**Automático (menor latência)**); o menu do nó no painel fixa um membro para que o grupo use apenas ele, **Adicionar ou remover nós** altera os membros, e as configurações do grupo definem o endereço e o intervalo de sondagem.

As regras de roteamento usam os nomes dos grupos como saídas: `proxy` por padrão, e qualquer outro grupo pelo próprio nome assim que tiver um membro conectado.

O menu de grupos só alterna qual grupo é exibido e editado; a rota é definida pelo modo de divisão ou pelo RoutingA. Os nomes dos grupos diferenciam maiúsculas de minúsculas e aparecem exatamente como foram salvos: `proxy` é o grupo usado por `default: proxy` no RoutingA. Um nome novo começa com uma letra latina, continua com letras latinas, dígitos ou sublinhado e tem no máximo 10 caracteres; `proxy`, `direct` e `block` são reservados independentemente de maiúsculas e minúsculas, e duplicatas são rejeitadas independentemente de maiúsculas e minúsculas. Um grupo sem servidores conectados aparece na lista do RoutingA, mas não pode ser selecionado ou salvo; um grupo usado pelo RoutingA não pode ser excluído.

## Iniciar o núcleo

**Iniciar** no painel, ou o botão de estado no topo da página, inicia o `v2raya_core` com a configuração atual. As alterações na página Configurações entram em vigor com **Salvar e aplicar**: um núcleo em execução é reiniciado com elas, e um núcleo parado as adota na próxima inicialização.

Quando o núcleo está em execução, os aplicativos o acessam pelas entradas locais:

| Entrada           | Endereço          | Roteamento                                                       |
| ----------------- | ----------------- | ---------------------------------------------------------------- |
| SOCKS5 com regras | `127.0.0.1:20170` | a configuração **Modo de divisão de tráfego da porta de regras** |

As portas são alteradas em **Configurações → Endereços e portas**; 0 fecha uma entrada. Para atender aos aplicativos sem configurar cada um, ative o proxy transparente.

## Roteamento

**Configurações → Divisão de tráfego** define como a porta de regras e o proxy transparente dividem o tráfego: usar o proxy para tudo, exceto o allowlist, usar o proxy apenas para o blocklist ou usar suas próprias regras RoutingA. O RoutingA é descrito em sua própria seção.

## Teclado

- Página Proxies, visão em lista: `Ctrl`+`A` seleciona todos os nós listados e `Esc` limpa a seleção; `/` vai para a busca nas páginas Proxies e Registros.
- Configurações: `Ctrl`+`S` salva. Editor RoutingA: `Ctrl`+`S` salva, `Tab` indenta.
- Diálogos com área de texto (importar, assinatura, scripts de rota, listas): `Ctrl`+`Enter` envia; `Esc` fecha qualquer diálogo.
- Registros: com foco, `Home`, `End`, `PgUp` e `PgDn` percorrem o registro.

No macOS, `Cmd` corresponde a `Ctrl`.
