# 라우팅 규칙

RoutingA는 v2rayA의 규칙 언어입니다. **설정 → RoutingA**에서 편집기를 엽니다. 규칙 적용 인바운드(SOCKS5/HTTP 규칙 적용)의 모드가 RoutingA일 때 해당 인바운드에 규칙이 적용되고, 투명 프록시 정책이 _규칙 포트와 동일_일 때 투명 프록시에도 적용됩니다. RoutingA에 연결된 사용자 지정 인바운드는 별도의 규칙 텍스트를 사용합니다. 아래를 참고하세요.

## 문법

한 줄에 규칙 하나를 작성합니다. 조건을 `&&`로 연결한 뒤 `->`와 아웃바운드를 적습니다. 규칙은 위에서 아래로 검사하며 처음 일치하는 규칙이 적용되고, 한 조건 안의 여러 항목은 OR로 처리됩니다. 예를 들어 `domain(full: a.com, domain: b.org)`는 두 호스트 중 하나에 일치합니다. `default:`는 어떤 규칙에도 일치하지 않는 트래픽의 아웃바운드를 지정합니다. v2rayA는 이 줄이 텍스트의 어디에 있든 항상 마지막에 전체 포괄 규칙으로 넣습니다. `default:` 줄이 없으면 일치하지 않은 트래픽은 첫 번째 프록시 그룹(보통 `proxy`)으로 갑니다. `#`으로 시작하는 줄은 주석입니다. v2rayA는 자체 규칙 몇 개를 앞에 추가합니다. 프록시 서버 주소와 Apple 푸시 서비스에는 직접 연결하며, `inboundTag(...)` 조건은 규칙의 일반적인 인바운드 적용 범위를 대체합니다.

```
default: proxy
domain(geosite:category-ads-all) -> block
domain(geosite:cn) -> direct
ip(geoip:private, geoip:cn) -> direct
```

도메인 일치는 호스트 이름을 대상으로 합니다. `domain:`은 해당 도메인과 하위 도메인, `full:`은 정확히 그 호스트 하나, `contains:`와 접두사 없는 값은 호스트 이름 어디든 그대로 포함된 리터럴 부분 문자열, `regexp:`는 Go의 RE2 문법으로 부분 일치(앵커 없음)합니다 — 도메인과 하위 도메인을 맞추려면 `(^|\.)example\.com$`처럼 앵커를 붙이세요. `.*\.example\.net`은 루트 도메인 `example.net`과 일치하지 않습니다.

| 조건              | 일치 대상                                                                                                                                                                                    |
| ----------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `domain(...)`     | `domain:`은 도메인과 하위 도메인, `full:`은 정확한 호스트, `contains:` 또는 접두사 없는 값은 리터럴 부분 문자열, `regexp:`는 Go RE2 패턴, `geosite:<category>`, `ext:"file.dat:tag"`; 여러 항목은 OR |
| `ip(...)`         | 주소, CIDR(IPv6는 따옴표로 묶음: `ip("2001:db8::/32")`), `geoip:<code>`, `ext:"file.dat:tag"`                                                                                                |
| `port(...)`       | 목적지 포트와 범위, `port(80, 443, 1000-2000)`                                                                                                                                               |
| `sourcePort(...)` | 출발지 포트                                                                                                                                                                                  |
| `network(...)`    | `tcp`, `udp`                                                                                                                                                                                 |
| `protocol(...)`   | 스니핑한 프로토콜: `http`, `tls`, `quic`, `bittorrent`(**인바운드 스니핑**을 켜야 함)                                                                                                        |
| `source(...)`     | 출발지 주소와 CIDR                                                                                                                                                                           |
| `inboundTag(...)` | 연결이 들어온 인바운드                                                                                                                                                                       |

## 아웃바운드

`proxy`, `direct`, `block`은 기본 제공됩니다. 그 외 프록시 그룹은 연결된 구성원이 있으면 그룹 이름으로 아웃바운드가 됩니다. 연결된 구성원이 없으면 규칙 적용에 실패합니다. 그룹 이름은 대소문자를 구분하며 저장된 그대로 표시됩니다. RoutingA 양식은 모든 그룹을 나열하지만 연결된 서버가 없는 그룹이나 이름 규칙을 따르지 않는 기존 그룹은 선택할 수 없고, 그런 그룹이나 없는 아웃바운드를 참조하는 규칙은 저장이 거부됩니다. `default:`나 규칙이 참조하는 그룹은 삭제할 수 없습니다. v2rayA 외부의 SOCKS 또는 HTTP 서버는 한 번 선언한 뒤 그룹처럼 사용합니다(`ext:` 파일은 규칙 데이터 디렉터리에 넣음).

```
outbound: office = socks(address: 192.168.1.10, port: 1080)
outbound: gateway = http(address: 10.0.0.1, port: 8080, user: 'name', pass: 'secret')
domain(domain: corp.example) -> office
```

## 카테고리

`geosite:` 카테고리는 v2fly의 [domain-list-community](https://github.com/v2fly/domain-list-community)에서, `geoip:` 코드는 [v2fly/geoip](https://github.com/v2fly/geoip)에서 가져옵니다. v2rayA는 처음 시작할 때 없는 파일을 다운로드하며, 패키지에서 자체 빌드를 제공할 수도 있습니다. 자주 사용하는 항목은 `geosite:cn`, `geosite:geolocation-!cn`, `geosite:category-ai-!cn`, `geosite:private`, `geosite:category-ads-all`, `geosite:greatfire`, `geosite:netflix`, `geosite:youtube`, `geosite:telegram`, `geosite:openai`, `geoip:cn`, `geoip:private`, 국가 코드입니다. `geosite:geolocation-!cn`, `geosite:category-ai-!cn` 같은 이름의 `!`는 부정이 아니라 범주 이름의 일부입니다. 속성으로 카테고리 범위를 좁힐 수 있습니다: `geosite:apple@cn`, `geosite:category-games@cn`.

Loyalsoldier 빌드에만 있는 이름(`gfw`, `apple-cn`, `google-cn`, `geoip:telegram`)은 이 파일들에 없습니다. 코어는 `illegal domain rule` 또는 `illegal ip rule` 오류로 해당 이름을 거부합니다. **blocklist 데이터 업데이트**는 해당 빌드를 `v2rayA/dist-v2ray-rules-dat`에서 `LoyalsoldierSite.dat`로 다운로드합니다. 이후 규칙에서 `domain(ext:"LoyalsoldierSite.dat:gfw")`로 사용할 수 있습니다.

## 분류 선택기

편집기에는 이 컴퓨터의 지오 파일을 살펴보고 `geosite:`, `geoip:` 또는 `ext:` 표현식을 만들어 주는 분류 선택기가 있습니다. 분류를 클릭하면 미리 보며 삽입할 대상으로 표시되고, 체크박스로 표시하거나 해제할 수 있습니다. 표시한 분류는 제거 가능한 칩과 개수로 보이며 **지우기**로 선택을 비웁니다. 선택은 페이지 이동, 검색, 파일 전환 뒤에도 유지되고 표시한 순서대로 삽입되며 각 분류가 자기 속성을 유지합니다. 분류를 바꾸면 필터가 새로 시작되고, 속성을 바꾸면 그 분류의 표시된 표현식만 바뀝니다. 목록 모드의 `domain(...)` 조건에 있는 버튼은 사이트 분류(`geosite.dat`, `LoyalsoldierSite.dat`)를 나열하고 고른 표현식을 쉼표로 구분해 해당 조건의 인수에 추가합니다. `ip(...)` 조건의 버튼은 IP 분류(`geoip.dat`)를 나열하며 같은 방식으로 동작합니다. 텍스트 모드에서는 머리글의 **지오 분류** 버튼이 사이트/IP 탭이 있는 같은 선택기를 열고 쉼표로 구분한 표현식을 커서 위치에 삽입합니다.

파일 선택에는 고정된 파일만 있습니다. 도메인에는 `geosite.dat`, `LoyalsoldierSite.dat`, IP 주소에는 `geoip.dat`입니다. `LoyalsoldierSite.dat`의 분류는 `ext:"LoyalsoldierSite.dat:gfw"`로 삽입됩니다(속성이 있으면 `ext:"LoyalsoldierSite.dat:apple@cn"`). 그런 이름은 `geosite.dat`에 없기 때문입니다.

분류 이름을 검색할 수 있고, 사이트 파일은 도메인 텍스트로도 검색할 수 있습니다(최소 2자; 결과는 도메인별로 묶여 이를 포함하는 분류를 보여 주며, 분류를 클릭하면 미리 볼 수 있습니다). 분류, 항목, 도메인 결과는 **더 불러오기**로 페이지 단위로 불러옵니다. 미리보기에는 파일에 기록된 경우 항목 유형(부분 문자열, 도메인, 전체 도메인, 정규식)과 그 분류에 있는 속성이 표시됩니다. 하나 이상의 속성을 클릭하면 그 속성을 모두 가진 항목으로 미리보기가 좁혀집니다(AND): `geosite:google@cn`은 `cn`을 요구하고 `geosite:google@cn@ads`는 둘 다 요구합니다. 속성 키는 소문자이며 `@`로 구분합니다. `geolocation-!cn`이나 `category-ai-!cn` 같은 geosite 이름의 `!`는 분류 이름의 일부입니다. `geoip:` 코드의 맨 앞 `!`는 코어의 반대 일치 접두사이며 이름의 일부가 아닙니다.

선택기는 자산 디렉터리의 파일만 읽으며 다운로드하거나 교체하지 않습니다. 실행 중인 코어는 시작할 때 불러온 사본을 유지하므로 파일을 바꾼 뒤에는 규칙과 코어가 일치하도록 코어를 다시 시작하세요(규칙을 저장하면 실행 중인 코어가 다시 불러와집니다). 파일이 없거나 읽을 수 없으면 오류와 함께 표시되고 검색이 비활성화됩니다. **blocklist 데이터 업데이트**가 `LoyalsoldierSite.dat`을 내려받는 경로입니다.

**설정 → 지오 자산**은 세 파일 모두의 사용 가능·없음·읽을 수 없음 상태, 크기, 수정일, 분류 및 항목 수, 그리고 서비스가 보고하는 로컬·원격 버전을 보여 줍니다. 여기서 목록을 새로 고치고, `LoyalsoldierSite.dat`을 업데이트하거나 삭제하며(사용자 지정 링크를 포함한 설정 행의 blocklist 업데이트와 동일), 이 분류 선택기를 열어 표현식을 복사할 수 있습니다. 서비스에는 `geosite.dat`과 `geoip.dat`의 업데이트 작업이 없습니다. 시작 시 없으면 다운로드되거나 패키지와 함께 설치됩니다.

현재 제한: 선택기에는 `geosite.dat`, `LoyalsoldierSite.dat`, `geoip.dat`만 나옵니다(다른 파일은 `ext:` 규칙을 직접 작성해야 함). 주소가 어느 CIDR에 속하는지 조회하지 않습니다. 그리고 규칙 저장은 파일 이름과 태그 이름을 검증하지만 속성 키는 검증하지 않으므로, 파일에 없는 속성을 직접 입력하면 저장되지만 어떤 항목과도 일치하지 않습니다.

## 편집기

목록 모드에서는 양식으로 각 규칙을 편집합니다. 텍스트 모드에서는 줄 번호, 구문 강조, 줄별 검사 결과를 표시합니다. 편집기 옆의 문법 안내에서 커서 위치에 예제를 삽입할 수 있으며, **템플릿** 섹션에는 일반적인 정책에 맞는 전체 규칙 세트가 있습니다. 자신의 규칙 위에 삽입하거나 전체 규칙 세트를 대체하세요. 규칙은 텍스트 파일로 가져오고 내보냅니다.

러시아 템플릿은 `geosite:category-ru`를 직접 연결하지만, 그보다 앞에 있는 예외 도메인과 나머지 트래픽은 프록시를 사용합니다. [routinga-russia](https://github.com/wywywywycloud/routinga-russia)의 내장 스냅샷이므로 자동 갱신되지 않으며, `category-ru`가 포함된 `geosite.dat`가 필요합니다.

러시아 IP 주소(`geoip:ru`)와 로컬 호스트 이름 및 IP 주소(`geosite:private`, `geoip:private`)도 직접 연결하며, 프록시 예외 규칙이 우선합니다.

이란 템플릿은 로컬 호스트 이름과 IP 주소(`geosite:private`, `geoip:private`), 이란 도메인(`geosite:category-ir`), 이란 IP 주소(`geoip:ir`)를 직접 연결하고 나머지 트래픽은 프록시를 사용합니다. `category-ir`가 포함된 `geosite.dat`가 필요합니다.

저장하면 실행 중인 코어가 새 규칙을 다시 불러옵니다. 코어가 규칙을 거부하면 v2rayA는 이전 규칙으로 되돌리고 문제가 된 텍스트가 명시된 코어 오류를 표시합니다. 중지된 코어는 다음 시작 시 규칙을 적용합니다.

## 사용자 지정 인바운드

RoutingA에 연결된 사용자 지정 인바운드는 해당 인바운드에만 적용되는 별도의 규칙 텍스트를 사용합니다. 정의가 아닌 규칙만 받습니다. `default:`와 `outbound:` 줄은 무시하며, 어떤 규칙에도 일치하지 않는 트래픽은 양식에서 선택한 그룹으로 보냅니다. 나머지 트래픽의 경로도 직접 지정하려면 `network(tcp, udp) -> direct`처럼 모든 트래픽에 일치하는 규칙으로 텍스트를 끝내세요.
