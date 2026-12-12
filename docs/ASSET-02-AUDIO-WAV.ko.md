# 프로젝트 PCM WAV 오디오 에셋

macOS·Windows Studio에서는 콘텐츠 서랍의 **프로젝트 에셋** 탭에서 **에셋 가져오기**를 선택합니다. 브라우저 Studio에서는 **프로젝트 메뉴 → WAV 오디오 에셋**에서 가져옵니다. 파일은 현재 프로젝트에 복사되고 프로젝트 폴더·portable `.vibereal` 묶음에 저장되므로 원본 파일 경로를 저장하지 않습니다. WAV 이름 변경과 파일 다시 연결은 같은 에셋 ID를 유지합니다. 레벨 행동이 참조하는 WAV는 먼저 행동에서 참조를 제거해야 삭제할 수 있습니다. 프로젝트 변경은 실행 취소·다시 실행과 자동 저장에 연결됩니다.

프로젝트 에셋 목록에서 오디오를 고르면 채널, 샘플 레이트, 비트 깊이, 길이를 확인하고 **미리 듣기**로 재생할 수 있습니다. 브라우저 Studio는 단순 멀티레벨 프로젝트의 형식 23 WAV 라이브러리를 편집하고 파일을 브라우저에서 직접 미리 듣습니다. 공용 함수, 프리팹, 사용자 컴포넌트, 객체 원본, 식별·출시 설정이 있는 프로젝트의 브라우저 편집은 아직 지원하지 않습니다. 프로젝트 파서가 재생 전에 파일 전체를 검사하며 지원하지 않는 WAV는 거부합니다.

## 지원 형식과 한도

- RIFF/WAVE 컨테이너의 비압축 PCM만 지원합니다. MP3, AAC, float PCM, ADPCM, RF64는 가져오지 않습니다.
- 샘플 레이트는 8~48 kHz, 채널은 1~2개, 샘플은 8 또는 16 bit여야 합니다.
- WAV 하나는 8 MiB, 재생 길이는 120초까지입니다. 한 프로젝트에는 32개까지 보관하며 base64 저장 크기 합계는 16 MiB까지입니다.
- 프로젝트 파일 한도 32 MiB도 적용됩니다. 개별 미디어 한도를 통과하더라도 전체 프로젝트가 이 한도를 넘으면 저장할 수 없습니다.

형식 23 프로젝트의 레벨 행동 형식 17은 **프로젝트 WAV 재생**과 **오디오 모두 정지**를 제공합니다. 재생 행동은 같은 프로젝트의 WAV ID를 고르고 선택적으로 반복합니다. 실제 사용하는 WAV만 배포본에 포함하고, 게임 UI 버튼·프로젝트 공용 함수에서는 레벨 WAV를 제어하지 않습니다. 네이티브 플레이어와 standalone HTML에서 최대 8개까지 동시 재생합니다. HTML은 Web Audio를 사용하며, 브라우저 자동 재생 정책에 따라 첫 화면 클릭이나 키 입력 뒤에 소리가 켜집니다. 게임 일시 정지·창 비활성화 때 재생을 멈추고 재개하면 이어서 재생하며, 레벨 이동·승패·다시 시작·페이지 종료 때 음원을 정지합니다.

`playAudio.bus`는 `effects`(생략 시 기본값)와 `music` 중에서 고릅니다. 공유 동작 편집기에서는 **플레이어 믹서 버스**라고 표시합니다. HTML 플레이어는 별도 음악·효과음 gain을 적용하고, 효과음에 이벤트를 일으킨 액터가 있으면 그 액터를 소리 위치로 사용합니다. 카메라 초점을 listener 위치로 삼아 HRTF 공간화와 1–24 scene units 선형 거리 감쇠를 적용하며, 음악은 위치에 따라 바뀌지 않습니다. 게임별 **게임 설정**에서 두 버스의 음량을 바꾸거나 초기화할 수 있고 값은 현재 브라우저에 저장됩니다. 저장소를 사용할 수 없어도 현재 세션의 음량 조정은 적용됩니다. Mac/Windows native 플레이어도 `effects`/`music`별 음량을 연결하고, `sourceActorId`가 있는 효과음에 같은 카메라 초점 기준 거리 감쇠를 적용합니다. Mac에서는 **플레이 > 소리 설정…**, Windows에서는 **게임 > 소리 설정…**에서 버스 음량을 바꾸거나 초기화하며 값은 현재 사용자 계정의 OS 설정에 게임별로 저장됩니다. native 출력은 거리 감쇠를 적용하지만 HTML의 HRTF 방향성 위치 효과는 제공하지 않습니다. 기본 음량은 100%이고, 위치 정보가 없는 효과음은 비공간 음원으로 유지합니다.

AUDIO-02 standalone HTML 조각은 PR #229에서 구현했다. 독립 리뷰에서 native 편집기의 bus 범위 표시 finding을 수정해 최종 리뷰 head `d4bed83c22d85b7d375bfe7c1ea35581f3946dd5`의 무발견([재리뷰 코멘트](https://github.com/zxcv859500/vibereal/pull/229#issuecomment-7648207302))을 확인하고 squash merge `5e7eddafb59aaba68f430bcc8206a8906560e2c4`로 2026-12-12 08:27:47Z 병합했다. Linux 자동 검증은 [별도 근거](verification/audio02-html-spatial-mixer-linux-20261212.json)에 기록했다. Web Audio는 모의 AudioContext로 확인했으므로 실제 스피커 출력, 브라우저별 자동 재생 정책, 물리적 위치감은 인수하지 않았다. 이번 native slice는 Mac/Windows 플레이어의 믹서 버스, 게임별 저장 음량 UI, 효과음 거리 감쇠를 추가하며 별도 근거는 [Linux 검증 기록](verification/audio02-native-mixer-linux-20261212.json)에 적는다. macOS/Windows 빌드·GUI·실제 오디오 장치와 native 방향성 공간 효과는 이 Linux 검증으로 확인하지 않는다.

AUDIO-01은 아직 진행 중입니다. 프로젝트 WAV 재생·정지·반복과 Mac/Windows 플레이어 연결은 PR #188에서, 세 개의 64 KiB 출력 버퍼를 사용하는 PCM 경로는 PR #189에서 병합했습니다. standalone HTML WAV 재생은 PR #228에서 구현해 병합했습니다. 최종 리뷰 head `7a7fb38f521a3aaf1a5eaa4d64f2060e9f30a0fb`는 추가 발견이 없었고([코멘트](https://github.com/zxcv859500/vibereal/pull/228#issuecomment-7647460339)), merge commit은 `0dcfa162bae6730d38c37b81e45dace69bdd0e38`입니다. 브라우저 Studio의 형식 23 WAV 에셋 편집은 **프로젝트 메뉴 → WAV 오디오 에셋**에서 제공하며, 자동 저장·portable bundle 왕복과 미참조 에셋의 삭제를 지원합니다. 이는 오디오 행동 작성 UI나 출력 장치 설정을 제공하지 않습니다. 프로젝트의 base64 WAV는 시작 때 디코딩되어 메모리에 남으므로 파일을 디스크에서 직접 스트리밍하지는 않습니다. PR #189의 macOS 패키지 실패가 보고한 WAV 미리듣기 초기화자와 오류 콜백은 PR #190에서 수정·병합했습니다. run #164는 PR #190의 `RuntimeAudio.mm`, `LevelWorkspace.m`, `ProjectAssets.m`를 arm64 컴파일 순서에서 통과한 뒤, 변경하지 않은 `GameUIDesigner.m:377`의 `NSPopUpButton.selectItem` 오류로 실패했습니다. x86_64 slice와 전체 package link에는 도달하지 않았습니다. [PR #189 기존 실패·Linux 근거](verification/audio01-pcm-streaming-linux-20261211/summary.json) · [PR #190 수정·리뷰·병합·arm64 컴파일 및 후속 실패 근거](verification/audio01-macos-preview-build-fix-linux-20261211/summary.json) · [브라우저 에셋 작성 근거](../verification/audio01-browser-authoring-linux-20261212/summary.json). 출력 장치 변경 복구와 실제 macOS·Windows 오디오 장치 및 GUI 인수도 남아 있습니다. 브라우저 실기기 오디오 장치·자동 재생 정책 인수는 Linux의 모의 preview 검사와 별도로 남습니다. 스켈레톤·애니메이션 클립, 재질·텍스처 렌더링은 별도 에셋/렌더링 기능입니다.

macOS와 Windows의 실제 파일 선택창·오디오 장치·GUI 재생은 각 운영체제에서 확인해야 합니다. Linux 검증은 WAV 파서, 저장·복원, 범위 검사와 두 native host 소스 연결을 확인하며 해당 OS 실기기 인수를 대신하지 않습니다.
