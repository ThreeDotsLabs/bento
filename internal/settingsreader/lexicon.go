package settingsreader

import (
	"sort"
	"strings"
	"sync"
)

var lexicon = map[string]string{
	"on":      "enable|enabled|enables|turn on|turn it on|turn them on|switch on|switch it on|wlacz*|wlaczone|yes|start|tell me|tell|mow mi|mow|mowcie|powiedz mi|powiedz|daj mi znac|let me know|daj znac|informuj*|use|uzyj|uzywaj|uzywac|korzystaj|korzystac|want|chce|chcialbym|would like|i'd like|keep it on|sync|synchronizuj*|synchronize|watch|obserwuj|sledz|follow|load|laduj|zaladuj|send|wysylaj|deliver|offer|give|daj|dawaj|allow|pozwol|zezwol*|play|odtwarzaj|graj|zagraj",
	"off":     "disable|disabled|turn off|switch off|off|take away|take it away|away|revoke|odbierz|zabierz|no longer|wylacz*|ignore|ignoruj*|skip|pomin|pomijaj|remove|usun|usuwaj|drop|get rid of|wywal|clear|wyczysc|no more|less noise",
	"show":    "show|shows|showing|display|pokaz*|widziec|widze|widac|see|visible|widoczn*|reveal|unhide|odkryj",
	"hide":    "hide|hidden|hiding|ukryj*|ukrywaj|schowaj*|chowaj|zwin z widoku|invisible",
	"neg":     "not|no|dont|doesnt|shouldnt|cant|wont|never|without|nie|bez|nigdy|stop|przestan|instead of|zamiast|isnt|arent|didnt|nothing|nic|none|zadnych|zadnego|zadne",
	"up":      "too little|za malo|too low|za nisko|not enough|za slabo|bigger|larger|large|big|increase|increased|more|higher|grow|zoom in|wieksz*|zwieksz*|powieksz*|wiecej|podnies|bump|raise|tiny|too small|za mal*|hard to read|cant read|trudno przeczytac|out of|run out|running out|runs out|brakuje|brak|too old|za star*|harder|try harder|think harder|bolder|thicker|pogrub*|grubsz*|newer|nowsz*|upgrade|update|zaktualizuj|aktualizuj|podbij|tiniest",
	"down":    "zoom it out|zoom the app out|zoom the window out|too much|za duzo|too high|za wysoko|smaller|decrease|decreased|less|reduce|shrink|zoom out|mniejsz*|zmniejsz*|pomniejsz*|mniej|obniz*|too big|too large|za duz*|huge|ogromn*|thinner|ciensz*|chudsz*",
	"default": "default|defaults|domysln*|built-in|builtin|wbudowan*|back to default|reset to default|factory|standard*|original*|oryginaln*|fabryczn*|stock",
	"always":  "always|zawsze|every time|za kazdym razem|whatever|regardless",
	"never":   "never|nigdy",
	"can":     "able to|be able to|can|could|may|allowed to|moga|moze|mogl*|pozwol im|let them|niech",
	"add":     "add|adds|adding|dodaj*|dodawaj|install|zainstaluj*|instaluj*|include|put|doinstaluj",
	"all":     "all|every|kazd*|wszystk*|whole|caly|cala|cale|calego|calej|entire",
	"run":     "run|runs|running|uruchamiaj|dzialaj|odpalaj|uruchom|odpal",
	"set":     "switch to|change to|set to|set it to|zmien na|ustaw na|przelacz na|przelacz|switch|make it|go with",
	"much":    "much|a lot|duzo|znacznie|way|lot",
	"little":  "a bit|bit|slightly|troche|ciut|odrobine|little|nieco|lekko",

	"new":            "new|nowy|nowa|nowe|nowej|nowego|nowych|nowym|nowa|create|utworz|stworz|otworz nowa",
	"term":           "terminal|terminals|termina*|konsol*|console|consoles|terminalowy",
	"shell":          "shell|shells|powlok*|zsh|bash|fish|shell tab|shell tabs|zakladk* shell*",
	"editor":         "editor|editors|edytor*|edytowan*|code editor",
	"diff":           "diff|diffs|dif*|roznic*|side by side diff|changes view",
	"markdown":       "markdown|markdowns|markdownie|markdowna|md|readme|readmes|documents|dokument*",
	"review":         "review|reviews|reviewing|przeglad zmian|code review|reviewu|review'u|rewiu|ranking|rankingu",
	"pr":             "pr|prs|pull request|pull requests|pull requesty|pull requestach|pull requestow|pr'y|pry|pr-y|pr-ach|prach|merge request|merge requests",
	"worktree":       "worktree|worktrees|worktreach|worktreeow|worktreow|worktrees'|work tree|work trees|drzewo robocze|drzewa robocze|checkout|checkouts|branch row|branches",
	"usage":          "usage|plan usage|zuzyci*|uzyci*|wykorzystani*|usage limits|plan limits|limity|limitow|weekly limit|session limit|quota|meter|meters|licznik zuzycia",
	"notify":         "notify|notifies|notification|notifications|notified|powiadom*|powiadamiaj*|ping|pinging|pings|pingowa*|alerts me",
	"keymap":         "keymap|keymapa|keymapy|keymape|mapa klawiszy|klawiszologi*|key bindings|keybindings|bindings|skroty klawiszowe",
	"sandbox":        "sandbox|sandboxes|sandboxa|sandboxie|sandboxem|sandboxy|sandboxow|piaskownic*|container|containers|kontener*|izolacj*|isolation",
	"github":         "github|githuba|githubie|gh|github.com",
	"search":         "search|search everywhere|szukaj*|wyszukiwa*|szukani*|title bar field|pole wyszukiwania|the field",
	"overview":       "overview|przeglad|przegladzie|board|tablic*|plansz*",
	"interface":      "app|the app|aplikacj*|screen|on screen|ekran*|interface|interfejs*|ui|menus|menu|menusy|whole window|cale okno|calego okna|caly interfejs|window text|everything",
	"concierge":      "concierge|concierga|conciergea|konsjerz*|concierz*",
	"tab":            "tab|tabs|zakladk*|kart*",
	"card":           "card|cards|kart*",
	"agent":          "agent|agents|agenta|agenci|agentem|agentow|agentom|agentami|claude|claude code|codex|ai",
	"file":           "file|files|plik*",
	"lines":          "line|lines|linie|linii|linia|linijk*|wiersz*|rows|row",
	"text":           "text|texts|tekst*|litery|liter|literki|characters|znaki|znakow|letters|writing|napisy",
	"font":           "font|fonts|fontu|fontem|czcionk*|typeface|typefaces|krój|kroj|kroju|face",
	"size":           "size|sizes|rozmiar*|wielkosc*|points|pt|punkt*|duzosc",
	"weight":         "weight|waga|wage|grubosc fontu|font weight",
	"thick":          "grubsz*|thickness|thick|thicker|thinner|grubosc|grubosci|pogrub*|bolder|ink|tusz|cienk*|ciensz*|wytluszcz*",
	"zoom":           "zoom it out|zoom the app out|zoom the window out|zoom|zoomed|powiekszeni*|przyblizeni*|przybliz*|skal*|scale|scaling",
	"dark":           "dark|darker|ciemn*|black|czarn*|night|nocn*|dark mode|tryb ciemny",
	"light":          "light|lighter|jasn*|white|bial*|day|dzienn*|light mode|tryb jasny",
	"auto":           "automatically|w systemie|jak w systemie|like the system|as the system|systemu|auto|automatic|automatyczn*|like macos|jak macos|follow the system|follow system|system theme|systemowy|as macos is|jak system",
	"appearance":     "appearance|theme|themes|motyw*|wyglad*|colour scheme|color scheme|schemat kolorow|mode|tryb",
	"colours":        "colours|colors|colour|color|kolor*|barwy|background|tlo|tla",
	"match":          "match|matches|matching|follow|follows|dopasuj*|zgodn*|like the window|jak okno|jak motyw|z motywem|the same as the window|same as the app",
	"esc":            "esc|escape|escapes|klawisz esc",
	"block":          "block|blocks|blocking|blokuj*|zablokuj*|swallow|eat|catch|przechwytuj",
	"reach":          "go to claude|go to the agent|goes to claude|goes to the agent|go through to|connect|connects|connect to|polacz*|laczyc|laczy|talk to|reach|reaches|reaching|dociera*|dotrze|dotrzec|przepuszczaj*|go through|get through|send esc|goes to|pass through|passed to|get to",
	"copy":           "copy|copies|copying|kopiuj*|skopiuj*|kopiowani*",
	"clipboard":      "clipboard|schowek|schowka|schowku|pasteboard",
	"select":         "select|selecting|selected|selection|zaznacz*|zaznaczeni*|highlight text|mark text",
	"finish":         "koniec|koncu|konca|end of|finish|finishes|finished|finishing|ends|ended|end|done|completes|completed|konczy|skonczy|skonczyl*|zakoncz*|konczenie|gotow*|exits|exit",
	"long":           "long|dlug*|dlugo|lengthy|slow",
	"build":          "build|builds|buildy|budowani*|kompilacj*|compile|command|commands|komend*|polecen*|polecenie|job|jobs|zadani*",
	"rerun":          "run again|rerun|re-run|re run|ponown* uruchom*|uruchom* ponown*|uruchomic jeszcze raz|odpal* ponown*|again|ponownego uruchomienia|ponowne uruchomienie|restart the command",
	"offer":          "offer|offers|offering|propose|proponuj*|zaproponuj|suggest|suggests|suggesting|sugeruj*|zasugeruj|podpowiadaj|ask to",
	"close":          "close|closes|closing|closed|zamyka*|zamknij|zamknie*|zamkniec*|zamkniet*",
	"closed tab":     "closed tab|closed tabs|zamkniet* kart*|zamkniet* zakladk*|closed tab's process|tab i closed|tabs i closed",
	"keep open":      "keep tabs open|keep the tab open|keep tab open|keep it open|keep them open|leave the tab open|leave tabs open|stay open|stays open|zostaw karte otwarta|zostawiaj karty otwarte|zostaw otwarta",
	"keep":           "keep|keeps|kept|trzymaj|zachowaj|zachowuj|przechowuj|around|stay|stays|zostan*|zostaw*|retain|hold|remember|pamietaj",
	"undo":           "undo|cofnij|cofnac|przywroc|bring back|restore|odzyskac|odzyskaj",
	"exit":           "exit|exits|exited|wyjdzie|wyjscie|/exit|ctrl-d|exits cleanly|clean exit|cleanly|program ends|program exits|quits|zakonczy sie",
	"program":        "program|programs|programu|proces|process|procesu|aplikacja w karcie|command",
	"working":        "working|works|pracuje|pracujacy|pracujacego|dziala|busy|zajety|while it works|w trakcie pracy|queues|w kolejce",
	"let finish":     "let it finish|let them finish|finish its work|finish their work|finish the work|keep working|keeps working|work on|works on|carry on working|dokonczy*|niech skonczy|niech pracuje dalej|niech dokonczy|pracuje dalej|dokonczyc prace",
	"stop agent":     "stop it|stop the agent|stop agent|stop a working agent|stop working agent|stop the working agent|interrupt|interrupts|interrupt it|przerwij*|przerywaj|zatrzymaj*|send it esc|kill it",
	"title":          "title|titles|name|names|named|nazw*|tytul*|tab name|tab names|tab title|tab titles|label|labels",
	"session":        "session|sessions|sesj*|conversation|rozmow*",
	"restart":        "restart|restarts|restarting|restarcie|restartu|restartowac|after a restart|after restart|po restarcie|next start|nastepnym starcie|nastepnym uruchomieniu|po ponownym uruchomieniu|relaunch|reopen bento|ponownym starcie",
	"quit":           "quit|quits|quitting|quit bento|bento quits|zamknieciu bento|wyjsciu z bento|zamknieciem bento|bento closes",
	"resume":         "resume|resumes|resumed|resuming|wznow*|wznawiaj*|carry on|carry on where they were|continue|continues|kontynu*|pick up where|pick up|just carry on|go on|dzialaj dalej|wracaj do pracy",
	"sleep":          "sleep|sleeps|asleep|sleeping|put to sleep|go to sleep|usyp*|uspij*|uspic|spia|spi|spac|zasypia*|zasnie|hibernat*|suspend*",
	"wake":           "wake|wakes|wake up|waking|woken|budz*|obudz*|wybudz*",
	"half hour":      "30 min|30 minutes|30 minut|half an hour|half hour|pol godziny|polgodziny",
	"one hour":       "1 h|1h|1 hour|an hour|one hour|godzina|godzine|1 godzina|po godzinie",
	"four hours":     "4 h|4h|4 hours|four hours|4 godziny|cztery godziny",
	"one day":        "1 day|one day|a day|24 h|24h|24 hours|dzien|doba|dobe|1 dzien|po dniu",
	"idle":           "idle|bezczynn*|just sit|nic nie rob*|stand still|do nothing|stay idle|quiet|spokoj*",
	"mark":           "mark|marked|marks|oznacz*|oznaczen*|interrupted|przerwan*|zaznaczon*|flag|flagged",
	"prompt":         "prompt|prompts|prompta|promptu|message|wiadomos*|text they get|what they are sent|polecenie",
	"send":           "send|sends|sent|sending|wysl*|wysyl*|wyslani*|after a send|po wyslaniu|po wysylce",
	"seconds":        "seconds|second|sekund*|secs",
	"sound":          "sound|sounds|dzwiek*|dzwieki|audio|beep|beeps|chime|ding|sygnal dzwiekowy|odglos*",
	"mute":           "mute|muted|wycisz*|silent|silence|cisza|quiet please|bez dzwieku|bez dzwiekow|no sound|no sounds",
	"needs you":      "needs me|needs you|need me|needs input|needs my input|potrzebuje mnie|potrzebuje mojej|czeka na mnie|waits for me|waiting for me|wants me|asks me|asks for input|pyta mnie|blocked|zablokowan*",
	"finished":       "finished|finishes|finish|done|zakonczeni*|zakonczy|skonczy|skonczyl*|gotow*|completed|completion|ukonczeni*|zakonczenia",
	"dock":           "dock|docku|doku|dok|dockiem",
	"badge":          "badge|badges|badgea|badge'a|plakietk*|count on the icon|counter|licznik|licznika|ikon* aplikacji|red number|liczba na ikonie",
	"icon":           "icon|icons|ikon*|ikonie|ikona",
	"feedback":       "feedback|opinion|opini*|zgloszeni*|zglos|report a bug|bug report",
	"share feedback": "share feedback|send feedback|give feedback|podziel sie opinia|przeslij opinie",
	"title bar":      "title bar|titlebar|top bar|pasek tytulu|gorny pasek|pasek u gory",
	"megaphone":      "megaphone|megafon*|tuba",
	"notice":         "notice|notices|in the window|w oknie|na oknie|top right|w prawym gornym rogu|in-app|w aplikacji|in app|toast in the window",
	"window":         "window|windows|okno|oknie|okna|okien",
	"pulse":          "pulse|pulses|pulsing|pulsuj*|puls|blink|blinks|blinking|mrug*|migaj*|miganie|miga|flash|flashes|flashing|animate the dot|animacja kropki",
	"status dot":     "status dot|dot|dots|kropk*|status light|lampk*",
	"macos":          "macos|mac os|osx|os x|system notification|system notifications|systemowe|systemowych|systemow*|notification center|centrum powiadomien|banner|banners",
	"background":     "background|in the background|w tle|tle|behind|unfocused|not in front|nie na wierzchu|inactive",
	"play":           "play|plays|odtwarzaj|odtworz|graj|zagraj|use the sound|use sound",
	"finished sound": "finished sound|finish sound|done sound|dzwiek zakonczenia|dzwiek ukonczenia",
	"shortcut":       "shortcut|shortcuts|skrot*|hotkey|hotkeys|keybinding|key binding|klawisz*|key for|keys for|chord|kombinacj*",
	"preset":         "preset|presets|preseta|zestaw",
	"jetbrains":      "jetbrains|intellij|idea|goland|webstorm|pycharm",
	"prefix":         "prefix|prefiks*|tmux|screen-like|like tmux|jak tmux|ctrl-b|leader key",
	"open":           "open|opens|opening|otwieraj*|otwiera|otworz|otwarci*|otwierani*|launch",
	"new tab":        "new tab|nowej karcie|nowa karta|nowej zakladce|own tab|osobnej karcie|osobnej zakladce|separate tab|its own tab|wlasnej karcie|new tabs|nowych kartach",
	"preview":        "preview|previews|podglad*|preview tab|karcie podgladu|podgladzie",
	"autosave":       "autosave|auto save|auto-save|autozapis*|automatyczny zapis|automatycznie zapisuj|zapisuj automatycznie|save automatically|saves by itself|save by itself",
	"save":           "save|saves|saving|zapisuj*|zapisz|zapis|zapisywa*",
	"window change":  "switch windows|switch window|window change|change windows|zmianie okna|zmiana okna|przelaczeniu okna|przelaczam okna|leave the window|other window|swtich windows",
	"focus":          "focus|focus change|lose focus|loses focus|fokus*|utracie fokusu|traci fokus|blur",
	"delay":          "delay|after a delay|after a second|delayed|opoznieni*|po chwili|po sekundzie|po opoznieniu|idle for a second",
	"unsaved dot":    "unsaved dot|unsaved marker|unsaved mark|modified dot|kropk* niezapisan*|niezapisan*|unsaved|modified mark|dirty dot",
	"delete":         "delete|deleting|deleted|deletion|usuwa*|usunieci*|usuwani*|kasow*|skasuj|trash|kosz",
	"ask":            "ask|asks|asking|pytaj*|zapytaj|pytanie|confirm|confirmation|potwierdz*|prompt me|ask me|ask first|pytal",
	"wrap":           "wrap|wraps|wrapping|soft wrap|soft-wrap|zawijaj*|zawijani*|zawin*|line wrap|wrapped|lamanie linii|lam linie|zlamane linie",
	"indent":         "indent|indented|indentation|wcieci*|wcinaj|under the text",
	"word count":     "word count|words count|count words|count of words|liczba slow|licznik slow|liczbe slow|liczenie slow|liczyc slowa|word counter|wordcount",
	"split":          "split|side by side|side by side with the? source|beside the source|obok zrodla|obok siebie|ze zrodlem obok|podzielon*|podzial|both|source and rendered|zrodlo i podglad",
	"rendered":       "rendered|renderowan*|rendered view|formatted|sformatowan*|wyrenderowan*|pretty",
	"source":         "source|sources|zrodl*|raw|surow*|plain text|kod zrodlowy",
	"serif":          "serif|serifs|szeryf*|book|ksiazkow*|literata|bookish",
	"writer":         "writer|plex|ibm plex mono|maszynopis",
	"quiet":          "quiet|cichy|the interface's font",
	"width":          "width|szerokosc*|szerok*|line width|dlugosc linii|columns|kolumn*",
	"narrow":         "narrow|waski|waska|waskie|wezsz*|72 characters",
	"medium":         "medium|sredni*|srednia|mid",
	"wide":           "wide|wider|szerok* linie|szersz*",
	"full":           "full|full width|cala szerokosc|cala szerokosc okna|na cala szerokosc|pelna szerokosc|pelny|whole pane|edge to edge|caly panel",
	"outline":        "outline|outlines|konspekt*|spis tresci|table of contents|toc|headings beside|naglowki obok|nawigacja po naglowkach",
	"images":         "image|images|obraz*|obrazki|obrazk*|pictures|zdjec*|grafik*",
	"remote":         "remote|from the internet|from the web|from the net|z internetu|z sieci|z neta|internet|web|online|zdaln*|zewnetrzn*",
	"local":          "local|lokaln*|from the worktree|z worktree|in the repo|w repo",
	"styles":         "styles|style|bold and italic|pogrubienia|kursywa|formatowanie|stylu",
	"smart lists":    "smart lists|smart list|inteligentne listy|kontynuuj liste|continue lists|auto bullets|bullets",
	"renumber":       "renumber*|renumer*|numbering|przenumeruj*|numeracj*|numerowani*",
	"brackets":       "bracket|brackets|nawias*|parenthes*|pairs|pary|quotes|cudzyslow*|auto close|autoclose",
	"paste link":     "paste link|paste a link|pasting a link|pasting a web address|wklej link|wklejanie linku|wklejony link|link from paste",
	"blame":          "blame|git blame|who changed|who last changed|kto zmienil|kto ostatnio zmienil|autor linii|annotate|author of the line",
	"usages":         "usages|usage list|find usages|uzyci* symbolu|odwolania|references|referencje",
	"popup":          "popup|pop-up|popupie|okienko|at the caret|przy kursorze|inline",
	"panel":          "panel|panelu|panelem|side panel|sidebar|side bar|pasek boczny|panelu bocznym|bocznym panelu|panel boczny|as a panel|docked",
	"dialog":         "dialog|dialogu|okno dialogowe|modal|popup window",
	"find in files":  "find in files|search in files|szukaj w plikach|wyszukiwanie w plikach|szukanie w plikach|grep",
	"vim":            "vim|vima|vimie|vimem|vi mode|vi keys|vim motions|vim mode|tryb vim|vimowe|neovim",
	"yank":           "yank|yanks|yanki|yankow",
	"hints":          "hints|hint|podpowiedz*|key hints|which-key|whichkey|podpowiedzi klawiszy",
	"server":         "language server|language servers|lsp|serwer jezyka|serwery jezykow|navigation|nawigacj*|go to definition|code navigation",
	"gopls":          "gopls|go navigation|go language server|go lsp",
	"vtsls":          "vtsls|typescript language server|typescript navigation|ts server|tsserver|typescript lsp|ts lsp",
	"rust-analyzer":  "rust-analyzer|rust analyzer|rust navigation|rust lsp|rust language server",
	"animation":      "animation|animations|animated|animate|animuj*|animacj*|animowan*|fade|fading|wygaszani*",
	"static":         "static|statyczn*|without the? animation|without animations|no animation|no animations|bez animacji|nieruchom*|without fading|bez wygaszania",
	"highlight":      "highlight|highlights|highlighting|podswietl*|podswietlani*|wyroznij*|wyroznia*|mark lines|zaznaczaj linie|live changes|zmian na zywo|zmiany na zywo|na zywo|live",
	"group":          "group|groups|grouping|grupuj*|grupowani*|pogrupuj|sort|sortuj*",
	"importance":     "importance|waznosc*|waznosci|wazno*|priority|priorytet*",
	"above":          "above|powyzej|more than|ponad|wiecej niz|only above|tylko powyzej",
	"files":          "files|plikow|plikach|pliki",
	"fold":           "fold|folds|folding|folded|zwijaj|zwin|zwiniet*|zwija|collapse|collapsed|zwijane|hide away",
	"lower":          "lower|lower its score|obniz|obnizaj|obnizyc|downrank|deprioriti*|lower score|nizej",
	"reviewed":       "reviewed|przejrzan*|count as reviewed|as reviewed|liczyc jako przejrzane|jako przejrzane|seen",
	"count":          "count|counts|counted|counting|licz*|zlicz*|policz*",
	"channels":       "channels|channel|kanal*|kanaly|kanalow|claude code channels",
	"comments":       "comments|comment|komentarz*|replies|odpowiedzi",
	"bots":           "bots|bot|botow|botami|boty|codecov|copilot|dependabot|renovate",
	"reviews":        "approved|approves|approval|approvals|changes requested|requested changes|request changes|zatwierdz*|akceptacj*|reviews|recenzj*",
	"review request": "review requested|review requests|asks me for a review|asks me for review|ask me for a review|asks for my review|requests my review|request my review|requested my review|someone asks me to review|prosb* o review|prosb* o przeglad|prosba o review|prosi mnie o review|prosi o review|prosby o review|poprosi mnie o review|my review is requested|reviewer",
	"checks":         "checks|check|ci|checki|checkow|checkach|testy na ci|pipeline|pipelines|workflow|workflows|actions|github actions|build status",
	"pass":           "pass|passes|passed|passing|green|zielon*|przejda|przejdzie|przeszly|przechodza|succeed|succeeds|success",
	"fail":           "fail|fails|failed|failing|failure|red|czerwon*|nie przejda|padnie|padna|wywali sie|break|breaks|broken|oblane|failuja",
	"weak checks":    "checks that do not block|checks that dont block|non-blocking|non blocking|not required|nieblokujace|nie blokuja|nie blokujace|ktore nie blokuja|optional checks|niewymagan*",
	"after merge":    "after i merge|after we merge|after the merge|after merging|after merge|after it is merged|after merged|po merge|po mergu|po zmergowaniu|po scaleniu|merge commit",
	"after push":     "after a push to the default branch|after pushing to main|after i push to main|push to main|push na main|pushu na main|po pushu na main",
	"suggest":        "suggest|suggests|suggestion|suggesting|sugeruj*|podpowiadaj|proponuj*|zaproponuj|propose|offer|proposal",
	"push":           "push|pushes|pushing|pushowani*|pushu|pusha|wypchn*|pushuje",
	"slim":           "slim|minimal|smukl*|uproszczon*|only the most urgent|compact badge|tylko najpilniejsz*|maly badge|small badge",
	"numbers":        "numbers|every mark|all marks|liczby|full badge|wszystkie znaczniki|detailed",
	"balloon":        "balloon|balloons|dymek|dymka|chmurk*|popup suggestion",
	"behind":         "behind|commits behind|how far behind|za mainem|w tyle|zaleg*|opoznienie wzgledem|behind main|ile commitow za|ile za mainem",
	"ahead":          "ahead|do przodu|naprzod|own commits|wlasne commity|commity do przodu|przed mainem|ahead of main|↑",
	"commits":        "commits|commit|commity|commitow|commitach",
	"merged":         "merged|zmergowan*|scalon*|mergniet*|already merged",
	"dim":            "dim|dimmed|dimming|przyciemn*|wyszarz*|greyed|grayed|faded|wyblakl*",
	"leave":          "leave|leave them|normal|normalnie|normaln*|as they are|jak sa|zostaw|nie ruszaj|untouched|plain",
	"no agents":      "without agents|without an agent|with no agents|no agents|bez agentow|bez agenta|idle worktrees|empty worktrees|puste worktree",
	"fetch":          "fetch|fetches|fetching|fetchuj*|fetchowa*|pobieraj*|pull in the background|aktualizuj w tle",
	"main":           "main|maina|mainie|master|default branch|domyslny branch|domyslna galaz|origin/main",
	"merge":          "merge|merging|mergowa*|scal*",
	"rebase":         "rebase|rebasing|rebasowa*|rebasuj*",
	"uncommitted":    "uncommitted|niezacommitowan*|niezacomitowan*|dirty|not committed|niescommitowan*|zmienionych plikow|changed files count|zmienione pliki",
	"remove":         "remove|removing|removed|usun*|usuwani*|delete|kasowani*",
	"connection":     "connection|connections|polaczeni*|ssh connection|polaczenie ssh|reuse the connection|controlmaster",
	"origin":         "origin|origina|remote check|sprawdz origin|check origin",
	"output":         "output|outputs|wyjscie|log gita|git output|what git prints|co git wypisuje|logi",
	"git":            "git|gita|gitem|gicie",
	"new spaces":     "new spaces|new space|nowe przestrzenie|nowych przestrzeni|nowa przestrzen|nowej przestrzeni|nowe space|new spaces'|by default for new spaces|for new spaces",
	"network":        "network|networks|siec|sieci|siecia|net|networking|firewall|zapor*|connectivity",
	"new sandbox":    "new sandboxes|new sandbox|set up a sandbox|setting up a sandbox|pick a sandbox|picking a sandbox|choose a sandbox|nowego sandboxa|nowy sandbox|nowych sandboxow|wybieram sandbox|ustawiam sandbox|konfiguruje sandbox",
	"preselect":      "preselect|preselected|pre-select|preselected network|domyslnie zaznacz*|wstepnie wybran*|usual|zwykl*|my usual",
	"viewed":         "viewed|viewed box|viewed checkbox|viewed checkboxes|obejrzan*|viewed boxes|zaznacz jako obejrzane",
	"checkbox":       "checkbox|checkboxes|check box|check boxes|pola wyboru|ptaszki|ptaszek|✓",
	"clone":          "clone|clones|cloning|klonuj*|sklonuj|klonowani*|klony|klon",
	"folder":         "folder|folders|folderze|folderu|katalog*|directory|directories|dir",
	"owner":          "owner|owners|wlasciciel*|org|organization|organizacj*",
	"repo name":      "repo name|repository name|repo's name|nazwa repo|nazwa repozytorium|just the repo|samo repo",
	"interpret":      "interpret|interpretuj*|rozumiej|understand|read sentences|read what i type|treat|traktuj",
	"read":           "read|reads|reading|odczyt|czytac|czytaj|czyta|widza|see them",
	"commands":       "commands|command|komend*|polecen*|polecenie|typed|what i type|wpisan*|wpisywan*",
	"log":            "log|logs|logging|loguj*|logowani*|logu|logow|logi|history of commands|commands.jsonl|zapis komend",
	"statusbar":      "status bar|statusbar|staus bar|pasek stanu|pasku stanu|pasek statusu|pasku statusu|bottom bar|dolny pasek",
	"compact":        "compact|kompakt*|smaller meter|numbers only|same liczby|tylko sesja|only the session|session and the tightest|tightest weekly|najciasniejsz*",
	"all windows":    "all usage windows|every usage window|wszystkie okna zuzycia|all windows|every window|wszystkie okna|kazde okno|full meter|all meters",
	"warn":           "warn|warns|warning|ostrzez*|ostrzegaj|amber|zolty|zolt*|pomarancz*",
	"alert":          "alert|alerts|alarm|alarmuj|alertuj|alarmy|red|czerwon*",
	"threshold":      "threshold|thresholds|prog|progi|progu|crossed|przekroczeni*|limit reached|osiagniety limit",
	"pace":           "pace|tempo|rate|run out before|skonczy sie przed|will run out|wyczerpie sie",
	"reset":          "reset|resets|resetuje|resetuja|resetu|resetem|odnawia|odnowi|odnowienie|renews|starts again|zaczyna od nowa",
	"share":          "share|shares|udzial*|czesc|part of the|portion",
	"weekly":         "weekly|week|tygodni*|tydzien|tygodniowy",

	"codex":             "codex|codexa|codexem|codeksa",
	"claude":            "claude|claude code|claude'a|claudea|claudem",
	"regular":           "regular|regularn*",
	"ibm plex sans":     "ibm plex sans|plex sans|ibm plex",
	"inter":             "inter|font inter",
	"jetbrains mono":    "jetbrains mono|jb mono",
	"source code pro":   "source code pro|source code|sourcecodepro",
	"shell integration": "shell integration|integracja z powloka|integracja shella|integracje shella|startup file|plik startowy|bento's startup file",
	"shell name":        "after the shell|shell's name|shell name|nazwa powloki|nazwe powloki|nazwa shella|nazwe shella",
	"running command":   "running command|the running command|running program|what runs|nazwa komendy|uruchomionej komendy|uruchomiona komenda",
	"agent name":        "agent's name|agent name|nazwa agenta|nazwe agenta|after the agent",
	"resume prompt":     "resume prompt|prompt after a restart|prompt wznowienia|tekst wznowienia|prompt po wznowieniu",
	"typescript":        "typescript|ts|javascript|js|tsx",
	"matching":          "matching|files matching|pasujace|wzorce|patterns|wzorcow",
	"branch":            "branch|branchu|branchy|branchach|galaz|galezi|galezie",
	"repo":              "repo|repos|repository|repositories|repozytori*",
	"owner-repo":        "owner-repo|owner dash repo",
	"owner/repo":        "owner/repo|folder per owner|folders per owner|folder na wlasciciela|foldery wlascicieli",
	"shared copy":       "shared copy|shared|wspolna kopia|kopia|kopie",
	"live":              "live|yours live|my live|moja zywa",

	"rule identical":  "identical changes|identical|identyczn*|same changes",
	"rule generated":  "generated|generated files|generated code|wygenerowan*|generowan*|codegen",
	"rule lock":       "lock files|lock file|lockfile|lockfiles|lock|locki|lockow|lockach|package-lock|go.sum|yarn.lock|pliki lock",
	"rule vendored":   "vendored|vendor|vendorowan*|third party|third-party|zewnetrzne biblioteki",
	"rule moved":      "moved|moved files|przeniesion*|renamed files|moved unchanged",
	"rule symlinks":   "symlinks|symlink|dowiazani*|symbolic links",
	"rule binary":     "binary|binary files|binarn*|binaries",
	"rule fixtures":   "fixtures|fixture|snapshots|snapshot|snapshoty|snapshotow",
	"rule whitespace": "whitespace|whitespace only|biale znaki|bialych znakow|spacje|formatting only|tylko formatowanie",
	"rule deleted":    "deleted files|usuniete pliki|usunietych plikow|removed files",
	"signal size":     "size within the change|change size|size of the change|rozmiar zmiany|wielkosc zmiany",
	"signal churn":    "churn|churnu|czestosc zmian|how often it changes|jak czesto sie zmienia",
	"signal authors":  "authors|number of authors|author count|autor*|liczba autorow|liczbe autorow|ilosc autorow",
	"signal age":      "file age|age|wiek pliku|wiek kodu pliku|old code|old code changed again|age of the code|wiek kodu|stary kod|starego kodu",
	"signal kind":     "kind of file|file kind|rodzaj pliku|typ pliku|file type",
	"score":           "signal|signals|sygnal*|score|scores|punktacj*|wynik*|points for|ranking",

	"agent kind":      "codex|claude|claude code|gemini|aider|opencode",
	"effort":          "effort|efforts|wysilek|wysilku|wysil*|reasoning|reasoning effort|thinking|myslenie|myslenia|think",
	"try harder":      "try harder|tries harder|think harder|think more|try more|give up too fast|give up too quickly|give up too easily|gives up|lazy|leniw*|starali sie bardziej|staraja sie bardziej|myslcie wiecej|mysl wiecej|wiecej myslenia",
	"low":             "low|niski|niskie|nisk*|minimal effort",
	"high":            "high|wysoki|wysokie|wysok*",
	"xhigh":           "extra high|xhigh|bardzo wysoki|bardzo wysokie|very high",
	"max":             "max|maximum|maksymaln*|maks|najwyzsz*",
	"run button":      "run button|przycisk run|przycisku run|the run button|run command|komenda run|run starts|run uruchamia|button run",
	"run in":          "run in|runs in|running in|dziala w|dzialaja w|uruchamiaj w|uruchamiane w|odpalaj w|run inside",
	"vm":              "vm|private vm|prywatna maszyna wirtualna|prywatnej maszynie wirtualnej|prywatnym vm|virtual machine|maszyn* wirtualn*|lima|vmka",
	"docker":          "docker|dockerze|dockera|dockerem|w kontenerze|in a container|in docker",
	"mac sandbox":     "mac sandbox|macos sandbox|sandbox maca|sandboxie maca|sandboxie macowym|macowy sandbox|macowym sandboxie|sandbox na macu|seatbelt|sandbox-exec",
	"no sandbox":      "no sandbox|without the? sandbox|without a sandbox|bez sandboxa|bez sandboxu|bez piaskownicy|on my mac|on the mac|na moim macu|na macu|bare metal|directly on my mac|unsandboxed|turn off the sandbox|wylacz sandbox|drop the sandbox|nie w sandboxie",
	"listed":          "https only|only https|nic poza https|tylko https|poza https|only listed|listed ports|tylko wymienione|only the listed|https and listed ports|lock down|zablokuj siec|nic wiecej niz https|nothing but https",
	"internet":        "internet only|just the internet|tylko internet|internet but not my mac|no local|no-local|bez lokalnych|bez portow maca",
	"open net":        "my mac's ports|mac's ports|ports on my mac|porty maca|porty mojego maca|internet and my mac's ports|internet and your mac's ports|my ports|moje porty|local ports|lokalne porty",
	"host net":        "host network|network host|host networking|sieci hosta|siec hosta|siec hostowa|--network host|network=host|host mode|tryb host|use host|na sieci hosta",
	"except":          "except|exception|exceptions|wyjatek|wyjatki|let through|przepusc|allow through",
	"postgres":        "postgres|postgresql|postgresa|postgresie|pg|database|databases|baza|bazy|bazie|bazy danych|mysql|redis|mongo|db",
	"expose":          "expose|exposes|exposed|wystaw*|publish|forward|forwarding|przekieruj|udostepnij|open port|otworz port|map port|zmapuj",
	"port":            "port|ports|porty|portu|portem|portow",
	"docker inside":   "docker inside|docker in the sandbox|docker inside the sandbox|docker socket|docker's socket|socket|sockecie|socketa|docker w sandboxie|docker wewnatrz|dockera w sandboxie|dostep do dockera|access to docker|docker-in-docker|docker in docker|run docker inside|uzywac dockera w|use docker inside|docker engine inside",
	"sudo":            "sudo|root|roota|rootem|admin rights|uprawnienia roota|superuser",
	"commit":          "commit|commits|commitowac|commitowanie|commituj|zacommitowac|commitow|committing|make commits|robic commity",
	"read only":       "read only|read-only|readonly|tylko do odczytu|tylko odczyt|do odczytu|tylko czytac|only read",
	"write":           "write|writes|writable|read and write|read-write|zapis*|edytowac|edit them|modify",
	"main checkout":   "main checkout|main checkout's|main checkoucie|main checkoutu|glownym checkoucie|glowny checkout|glownego checkoutu|the main worktree|glownym worktree",
	"other worktrees": "other worktrees|other worktree|inne worktree|innych worktree|inne worktrees|innych worktrees|pozostale worktree|sibling worktrees|the rest of the worktrees",
	"bento tools":     "bento's tools|bento tools|narzedzi bento|narzedzia bento|narzedziami bento|tools of bento|bento's mcp|narzedzi bentou|bento mcp",
	"all spaces":      "all spaces|every space|each space|wszystkich przestrzeniach|wszystkie przestrzenie|wszystkich przestrzeni|kazdej przestrzeni|wszystkich spaceach|all the spaces|every space's",
	"this space":      "this space|only this space|tej przestrzeni|tylko tej przestrzeni|tylko ta przestrzen|its own space|wlasnej przestrzeni",
	"home config":     "home config|claude config|claude setup|my claude setup|~/.claude|konfiguracj* claude|ustawienia claude|my claude settings|claude settings",
	"skills":          "skills|skill|skille|skilli|skillami|skillach|skilla|~/.claude/skills|~/.agents/skills|agent skills|umiejetnosci",
	"memory":          "memory|ram|pamiec*|pamieci|oom|memory limit",
	"cpu":             "cpu|cpus|cores|core|rdzen*|procesor*|processor|processors",
	"all cpu":         "all the cpu|all the cpus|all cpus|all cpu|all the cpu it can|as much cpu as it can|wszystkie procesory|cale cpu|calego cpu|caly procesor|ile tylko moze|all cores|wszystkie rdzenie",
	"percent":         "percent|procent*|%",
	"disk":            "disk|disks|dysk*|storage|space on disk|miejsce na dysku|miejsca na dysku|disk space",
	"vm stop":         "stop after|stops after|zatrzymaj po|shut down after|idle timeout|keeps running|stop the vm",
	"tool node":       "node|nodejs|node.js|nodea|noda|npm version",
	"tool python":     "python|python3|pythona|pythonie",
	"tool go":         "golang|go version|go toolchain|wersja go|gola|go",
	"tool java":       "java|javy|jdk|temurin",
	"tool rust":       "rust|rusta|rustc|cargo",
	"tool ruby":       "ruby|rubiego",
	"tool bun":        "bun|buna",
	"tool deno":       "deno",
	"tool uv":         "uv",
	"tool pnpm":       "pnpm",
	"tool maven":      "maven|mvn",
	"tool zig":        "zig",
	"tool terraform":  "terraform|terraforma",
	"tool kubectl":    "kubectl",
	"tool helm":       "helm",
	"latest":          "latest|newest|najnowsz*|most recent|too old|za star*|outdated|nieaktualn*|update|upgrade|zaktualizuj|aktualizuj|podbij|nowsz*|newer",
	"lts":             "lts",
	"version":         "version|wersj*|v",
	"package":         "package|packages|pakiet*|apt|apt-get|deb",
	"image":           "image|images|obraz*|obrazu|obrazie|dockerfile",
	"created":         "after creating|after i create|when a worktree is made|when i create|when creating|on create|on-create|after a worktree is made|after making a worktree|po utworzeniu|po stworzeniu|przy tworzeniu|gdy powstanie|po zalozeniu|new worktree is made|is created",
	"removed":         "before removing|when removing|on remove|on-remove|before a worktree is removed|przed usunieciem worktree|przy usuwaniu worktree|when a worktree is removed|is removed",
	"path":            "path|sciezk*|location|lokalizacj*|go to|goes to|go into|go in|goes in|live in|lives in",
	"gpu":             "gpu|gpus|graphics card|karta graficzna|karty graficznej|metal|cuda",
	"webkit":          "webkit",
	"setup":           "setup script|skrypt startowy|before the agent starts|przed startem agenta|at every start|przy kazdym starcie",
	"env":             "env|environment|variable|variables|env var|env vars|zmienn*|srodowisk*",
}

var weights = map[string]float64{
	"vim": 3, "sudo": 3, "bots": 3, "gpu": 3, "webkit": 3, "gopls": 3, "vtsls": 3, "rust-analyzer": 3, "blame": 3, "channels": 3,
	"viewed": 3, "esc": 3, "dock": 3, "pulse": 3, "autosave": 3, "word count": 3, "outline": 3, "smart lists": 3,
	"renumber": 3, "rerun": 3, "unsaved dot": 3, "find in files": 3, "review request": 3, "weak checks": 3,
	"after merge": 2.5, "behind": 3, "ahead": 3, "uncommitted": 3, "fetch": 2.5, "pace": 3, "no agents": 2.5,
	"docker inside": 3, "main checkout": 3, "other worktrees": 3, "bento tools": 3, "home config": 3, "skills": 3, "new spaces": 3, "new sandbox": 2.5,
	"closed tab": 3, "let finish": 2.5, "stop agent": 2.5, "try harder": 3, "run button": 3, "host net": 2.5,
	"listed": 2.5, "open net": 2.5, "no sandbox": 2.5, "all cpu": 3, "mute": 3, "highlight": 2.5, "static": 2,
	"compact": 2.5, "interpret": 1.5, "split": 2.5, "serif": 2.5, "jetbrains": 2.5, "prefix": 2.5, "macos": 2.5,
	"notice": 2.5, "status dot": 2, "badge": 2, "copy": 2, "clipboard": 2, "agent": 1, "file": 1, "files": 1,
	"lines": 1, "window": 1, "text": 1.5, "tab": 1.5, "card": 1.5, "program": 1, "working": 1.5, "long": 1,
	"build": 1, "commands": 1.5, "path": 1, "folder": 1.5, "version": 1, "commits": 1.5, "select": 1.5,
	"interface": 2, "zoom": 2.5, "tool go": 2, "shortcut": 2,
}

var functional = map[string]bool{
	"on": true, "off": true, "show": true, "hide": true, "neg": true, "up": true, "down": true, "default": true,
	"always": true, "never": true, "can": true, "add": true, "all": true, "much": true, "little": true,
	"keep": true, "run": true, "set": true,
}

var areas = map[string]bool{
	"term": true, "editor": true, "diff": true, "markdown": true, "review": true, "pr": true, "usage": true,
	"notify": true, "keymap": true, "sandbox": true, "github": true, "search": true, "overview": true,
	"concierge": true, "worktree": true, "shell": true, "network": true,
}

var stopwords = map[string]bool{}

const stopwordText = `a an the to in on of for with my me i im i'm it its is are be been being should would could please
when while so that this these those just also too as at by from and or then there here what make makes made set sets
change changes zmien zmienic ustaw ustawic get gets got them they their we our you your us do does did have has had
into onto than like liek some any very really now again want wants wanna gonna need needs let lets ok okay pls plz
w we na do z ze i o po sie mi mnie moj moja moje moich mojego tez tylko jak gdy kiedy zeby by ma maja byc jest sa to
ten ta tego tej ktory ktora ktore ktorych proszę prosze trochę bardzo jeszcze juz a ale lub albo czy oraz u im ich
jego jej nam was wam niech powinny powinien powinna powinno musi musza mozna mogl please can't if only ever
which who whom one ones each way where how why what's s t d ll ve re m
maja byc prostu bento bentos przed before wedlug wg turn back about kindly actually basically maybe perhaps somehow anyway hey yo still chyba jakos takze rowniez moze moglbys mozesz czy mogl mogla prosba hej potrzebuja potrzebuje potrzebujemy needed przy dla od przez pod nad just only even nawet sobie swoje swoj swoja chcialbym bym abys zrob zrobic`

func init() {
	for _, w := range strings.Fields(stopwordText) {
		stopwords[fold(w)] = true
	}
	for _, w := range strings.Fields(plainWordText) {
		plainWords[fold(w)] = true
	}
	delete(stopwords, "only")
	delete(stopwords, "tylko")
}

var plainWords = map[string]bool{}

const plainWordText = `tests test testy testow hit hits fix fixes fixed bug bugs code work works stuck slow slower fast faster
better smarter project projects issue issues task tasks team people person thing things stuff problem problems
please thanks thank dzieki dziekuje hello hi hey cool nice great awful broken weird strange today tomorrow
napraw popraw blad bledy dziala szybciej wolno wolniej lepiej lepsze gorzej zadanie projekt projekty kod
since because bo poniewaz ze until`

type patWord struct {
	text     string
	stem     bool
	optional bool
}

type phrase struct {
	words    []patWord
	concepts []string
}

var (
	buildOnce   sync.Once
	exact       map[string][]string
	stems       map[string][]string
	stemLens    []int
	phrases     map[string][]phrase
	stemFirst   []phrase
	vocab       map[int][]string
	phraseVocab map[int][]string
	stemVocab   []string
)

func build() {
	buildOnce.Do(func() {
		exact, stems, phrases = map[string][]string{}, map[string][]string{}, map[string][]phrase{}
		vocab, phraseVocab = map[int][]string{}, map[int][]string{}
		lens := map[int]bool{}
		words := map[string]bool{}
		inPhrases := map[string]bool{}
		names := make([]string, 0, len(lexicon))
		for c := range lexicon {
			names = append(names, c)
		}
		sort.Strings(names)
		for _, c := range names {
			for _, form := range strings.Split(lexicon[c], "|") {
				form = strings.TrimSpace(fold(form))
				if form == "" {
					continue
				}
				parts := strings.Fields(form)
				if len(parts) == 1 {
					w := wordForm(parts[0])
					if p, ok := strings.CutSuffix(w, "*"); ok {
						stems[p] = appendOnce(stems[p], c)
						lens[len(p)] = true
						if len(p) >= 5 {
							stemVocab = append(stemVocab, p)
						}
						continue
					}
					exact[w] = appendOnce(exact[w], c)
					words[w] = true
					continue
				}
				ph := phrase{concepts: []string{c}}
				for _, p := range parts {
					pw := patWord{text: wordForm(p)}
					pw.text, pw.optional = strings.CutSuffix(pw.text, "?")
					pw.text, pw.stem = strings.CutSuffix(pw.text, "*")
					if !pw.stem {
						inPhrases[pw.text] = true
					}
					ph.words = append(ph.words, pw)
				}
				if ph.words[0].stem || ph.words[0].optional {
					stemFirst = append(stemFirst, ph)
				} else {
					phrases[ph.words[0].text] = append(phrases[ph.words[0].text], ph)
				}
			}
		}
		for l := range lens {
			stemLens = append(stemLens, l)
		}
		sort.Sort(sort.Reverse(sort.IntSlice(stemLens)))
		for w := range words {
			if len(w) >= 4 && !stopwords[w] {
				vocab[len(w)] = append(vocab[len(w)], w)
			}
		}
		for w := range inPhrases {
			if len(w) >= 4 && !stopwords[w] && !words[w] {
				phraseVocab[len(w)] = append(phraseVocab[len(w)], w)
			}
		}
		for l := range vocab {
			sort.Strings(vocab[l])
		}
		for l := range phraseVocab {
			sort.Strings(phraseVocab[l])
		}
		sort.Strings(stemVocab)
		buildShortcuts()
	})
}

func appendOnce(list []string, c string) []string {
	for _, x := range list {
		if x == c {
			return list
		}
	}
	return append(list, c)
}

func wordConcepts(w string) []string {
	out := exact[w]
	for _, l := range stemLens {
		if l > len(w) {
			continue
		}
		for _, c := range stems[w[:l]] {
			if !hasConcept(out, c) {
				out = append(cloneList(out), c)
			}
		}
	}
	return out
}

func wordForm(w string) string {
	w = strings.TrimSuffix(w, "'s")
	return strings.ReplaceAll(w, "'", "")
}

func cloneList(list []string) []string { return append([]string(nil), list...) }

func known(w string) bool {
	if stopwords[w] || plainWords[w] || len(exact[w]) > 0 || len(phrases[w]) > 0 {
		return true
	}
	for _, l := range stemLens {
		if l <= len(w) && len(stems[w[:l]]) > 0 {
			return true
		}
	}
	return isVocabWord(w)
}

func isVocabWord(w string) bool {
	for _, list := range [][]string{vocab[len(w)], phraseVocab[len(w)]} {
		for _, v := range list {
			if v == w {
				return true
			}
		}
	}
	return false
}

func nearest(w string) (string, bool) {
	max := 1
	if len(w) >= 9 {
		max = 2
	}
	for _, list := range []map[int][]string{vocab, phraseVocab} {
		best, bestD, tie := "", max+1, false
		for l := len(w) - max; l <= len(w)+max; l++ {
			for _, v := range list[l] {
				d := dl(w, v, max)
				switch {
				case d < bestD:
					best, bestD, tie = v, d, false
				case d == bestD && v != best && !sameConcepts(v, best):
					tie = true
				}
			}
		}
		if best != "" {
			return best, !tie
		}
	}
	for _, p := range stemVocab {
		if len(w) < len(p) {
			continue
		}
		if dl(w[:len(p)], p, 1) <= 1 && w[:len(p)] != p {
			return p + w[len(p):], true
		}
	}
	return "", false
}

func sameConcepts(a, b string) bool {
	ca, cb := wordConcepts(a), wordConcepts(b)
	if len(ca) == 0 || len(ca) != len(cb) {
		return false
	}
	for _, c := range ca {
		if !hasConcept(cb, c) {
			return false
		}
	}
	return true
}

func matchPhrase(toks []token, i int) (int, []string) {
	bestN := 0
	var best []string
	try := func(ph phrase) {
		if n, ok := phraseAt(toks, i, ph.words); ok && n > bestN {
			bestN, best = n, ph.concepts
		} else if ok && n == bestN && n > 0 {
			for _, c := range ph.concepts {
				best = appendOnce(cloneList(best), c)
			}
		}
	}
	for _, ph := range phrases[toks[i].w] {
		try(ph)
	}
	for _, ph := range stemFirst {
		try(ph)
	}
	if bestN == 1 {
		return 0, nil
	}
	return bestN, best
}

func phraseAt(toks []token, i int, words []patWord) (int, bool) {
	if len(words) == 0 {
		return 0, true
	}
	pw := words[0]
	if i < len(toks) && toks[i].kind == tWord && toks[i].spaceName == "" && wordFits(toks[i].w, pw) {
		if n, ok := phraseAt(toks, i+1, words[1:]); ok {
			return n + 1, true
		}
	}
	if pw.optional {
		return phraseAt(toks, i, words[1:])
	}
	return 0, false
}

func wordFits(w string, pw patWord) bool {
	if pw.stem {
		return strings.HasPrefix(w, pw.text)
	}
	return w == pw.text
}

func weight(c string) float64 {
	if functional[c] {
		return 0
	}
	if w, ok := weights[c]; ok {
		return w
	}
	return 2
}
