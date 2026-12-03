# Obce v kostce
This is a spec for a data aggregation tool Obce v kostce (proposal [here]("./Specifikace Obce v kostce.pdf") ). It takes data on municipalities and puts it in one place for interested mayors, council workers and members and researchers to use. Our goal is to provide municipalities a simple way to view data about themselves in context. Our data principles are: 
- Data is always traceable back to its source 
- Data is being updated, so that the tool isn't stuck with just 5 year old data 

The tool consists of the following layers:

1. Data layer -- core is a PostgreSQL database that stores data and metadata.
2. Dashboards -- for a given obce, populates thematic dashboards that dispaly data and puts them in context of municipalities in the vicinity and CZ averages
3. Data explorer -- easily find a number/time series (eg. "How many property crimes have we had in the past few years?"), create and download a chart of table from that 
4. Data exports -- based on mucicipality and theme (see demo "obcevkostce.ceskepriority.cz")
5. API -- data exports from the data layer (see demo "obcevkostce.ceskepriority.cz/api")


## Sources 
ČSÚ / CZSO: Czech statistical office, a cornerstone source. Mainly demographics. Accesible through the [DataStat API](https://csu.gov.cz/zakladni-informace-pro-pouziti-api-datastatu)
Monitor státní pokladny: Data on all budgetary matters 
Policie ČR (Mapa kriminality)
Agentura pro sociální začleňování: Social exclusion index and its components (https://mmr.gov.cz/cs/microsites/socialni-zaclenovani/index-socialniho-vylouceni)
EKČR open data (number of debtors per obce) 


## Database spec 
NN = not null

**Source**
Source ID PK 
Source name TXT NN 
Homepage URL 

**Dataset**
Dataset ID TXT (PK) -- mirrors source conventions
Source ID (FK Source)
Dataset name TXT NN

**Release**
Release ID (PK, Serial)
Dataset ID (FK dataset) 
Label TXT NN 
Published at Date NN 
Retrieved at Date NN 
Source url TXT 
raw_uri URL NN -- link to raw dataset file 
loading_code URL NN -- link to code that loaded the relase 
code version GIT SHA NN 
supersedes (FK relase id) -- for revisions etc 
notes TXT


**Aggregation method**
Enum: SUM, WEIGHTED MEAN, MEAN, NONE

**Indicator**
Indicator ID TXT (PK)
Indicator name TXT NN 
Unit of measure TXT
Definition TXT
Normalisable BOOL -- can it be computed eg. per capita or per debtor?
Normalisation indicaotr (FK Indicator) -- eg. population size
Aggregation method Aggregation method NN
Weight indicator (FK Indicator) -- for weighted mean


**Series**
Series ID TXT (PK)
Indicator ID (FK indicator) 
Breakdown JSONB NN default {} (eg. "{"sex":"F","age":"65+"}")
unique (Indicator ID, Breakdown)

**Observation**
Series ID (FK series)
Municipality ID (FK municipality)
Period DATERANGE NN
Value NUMERIC NN
Release ID (FK release) NN
PK Series ID + Muncipality ID + Period + Release ID

All except admin forbidden from updating, deleting

**Current observations** (materialised view)
View from observations, just the most recent relase for each observation

**Municipality**
Municipality ID (PK) -- copies ČSÚ id obce
Municipality name TXT NN
Municipality type TXT -- Obce < Městys < Město < Statutární město < Krajské město < Hlavní město

**Group of municipalities**
Group ID (PK) -- mirrors ČSÚ if available (Kraje, obce)
Group Name TXT NN
Group type TXT -- eg. ORP, Kraj, Společenství obcí
Parent Group (FK Group) -- for eg. ORP <- Okres <- Kraj 

**Municipality<->Group**
Group ID (FK Group) 
Muncipality ID (FK Municipality)

## Narativy

### Demografie

Šablona textu, který generuje `web/narrative/demografie.go` (jedna funkce na fakt).

V_OBCI <- V obci / Ve městě / V městysi / Ve statutárním městě / V krajském městě / V Praze
OBEC <- Obec / Město / Městys
O <- Jméno obce
X <- Údaj
REGION <- první skupina ve srovnání typu ORP / okres / kraj (výchozí: ORP pro obce do 5 000 obyvatel, kraj od 5 000)
SROVNÁNÍ <- všechny skupiny ve výběru srovnání (výchozí: REGION, podobně velké obce, ČR); vždy aspoň jedna, jinak ČR. V textu se jmenují rolí: „v SO ORP / v okrese / v kraji / v podobně velkých obcích / v ČR“; jednotlivé obce ve výběru se do textu nepromítají
[[...]] <- fakt
{a|b|c} <- varianta podle dat

Srovnávací věta jmenuje všechny skupiny SROVNÁNÍ, vždy v pořadí výběru, aby skupiny stály v každé větě na stejném místě; skupiny se stejným výsledkem sdílejí jednu část, umístěnou podle první z nich: „srovnatelná s krajem, výrazně nižší než v podobně velkých obcích i v ČR“. Nepotvrzené rozdíly následují za středníkem. Rozdíl rozhoduje test: u porodnosti, úmrtnosti a migrace odhad modelem (rozdíl při pravděpodobnosti nad 90 %, „výrazně“ nad 97,5 %); u věkových podílů, průměrného věku a indexu závislosti rozdíl aspoň 1 p. b. / 1 rok / 2 body („výrazně“ od 5 p. b. / 3 let / 8 bodů) – počítají všechny obyvatele, nejde o vzorek, takže je text nepřipisuje náhodě. Nepotvrzený rozdíl u měr text uvádí s „rozdíl ale není průkazný“.

V_OBCI O žije X obyvatel – jde o {největší | X. největší} obec v REGIONU (z X) a X. největší v ČR (z X). Počet obyvatel {dlouhodobě roste | dlouhodobě klesá | zůstává dlouhodobě stabilní (změna do ±2 %)}: od roku [první rok] {přibylo | ubylo} X obyvatel (±X %). {Podobný vývoj má i REGION (±X %) | Obyvatel tu ubývá/přibývá {výrazně} rychleji/pomaleji než v REGIONU (±X %) | Obyvatel tu ubývá/přibývá, zatímco v REGIONU přibylo/ubylo X % | Obyvatel tu ubývá/přibývá, zatímco v REGIONU se jejich počet téměř nezměnil (±X %) | Zatímco v REGIONU za stejnou dobu přibylo/ubylo X %, tady se počet obyvatel téměř nezměnil}{, podobně jako v celé ČR (±X %) | ; v celé ČR naopak přibylo/ubylo X % | ; v celé ČR přibylo/ubylo jen X % | ; v celé ČR přibylo/ubylo dokonce X %} (ČR jen když vychází jinak než REGION; podobně velké obce se tu neuvádějí – jejich vývoj od roku 2000 zkresluje zařazení podle dnešní velikosti). {Patří tak k 10 % obcí REGIONU, kde počet obyvatel rostl/klesal nejrychleji.} (jen v horní/dolní desetině). Podobný = rozdíl pod 3 p. b. (nebo pod 30 % změny REGIONU), výrazně = rozdíl aspoň 10 p. b. V posledních letech {se trend zrychlil | se trend zpomalil | se trend obrátil | trend pokračuje | se růst/pokles zastavil | zůstává počet obyvatel stabilní}: od roku [t − 5] {přibylo | ubylo} X obyvatel (±X %).

Změnu počtu obyvatel jde rozdělit na přirozený přírůstek (rozdíl mezi živě narozenými a zemřelými) a čistou migraci (rozdíl mezi přistěhovalými a vystěhovalými). V O lze změnu připsat {hlavně přirozenému přírůstku | hlavně přirozenému úbytku | hlavně migraci | kombinaci migrace a přirozeného přírůstku/úbytku}. Přirozený přírůstek je rozdíl mezi živě narozenými a zemřelými, čistá migrace rozdíl mezi přistěhovalými a vystěhovalými. V posledních letech ([t − 2]–[t]) {převažují narození nad zemřelými | převažují zemřelí nad narozenými}, v průměru o X ročně. Porodnost (živě narození na 1 000 obyvatel) je X ‰ – [[srovnání]]. Úmrtnost (zemřelí na 1 000 obyvatel) je X ‰ – [[srovnání]]. V posledních letech se do obce ročně přistěhuje v průměru X lidí a odstěhuje X; saldo migrace je X ‰ – [[srovnání]].

Obyvatelé mají průměrný věk X let – populace je tedy {starší než | mladší než | přibližně stejně stará jako} [[srovnání]]. Obyvatelstvo dlouhodobě {stárne | mládne} – průměrný věk se od roku [první rok] {zvýšil | snížil} o X roku. X obyvatel je v produktivním věku 15–64 let (X %), X v dětském věku 0–14 let (X %) a X v důchodovém věku 65+ (X %). OBEC má {víc | méně} {dětí | lidí v produktivním věku | seniorů} než [[srovnání]] (jen rozdíly; bez rozdílů: „Podíly dětí, lidí v produktivním věku i seniorů jsou podobné jako v …“).

Pro ekonomiku je důležitý **index závislosti**, který říká, kolik závislých osob (dětí a seniorů) připadá na 100 osob v produktivním věku. V_OBCI připadá na 100 obyvatel produktivního věku X dětí a X seniorů, celkový index závislosti je tedy X. Index se dlouhodobě {zvyšuje | snižuje} – od roku [první rok] {vzrostl | klesl} o X bodů. Trend lze připsat hlavně tomu, že {přibylo | ubylo} {seniorů | dětí}. Index závislosti je [[srovnání]].

Upozornění (jen když platí): malá obec (pod 1 000 obyvatel) – míry jsou odhady za 3 roky; skok v roce 2021 – navázání na sčítání lidu; skok v migraci 2022 – započítání uprchlíků z Ukrajiny s dočasnou ochranou.

Odchylky od původního návrhu: „úhrnná porodnost“ znamená úhrnnou plodnost (počet dětí na ženu), kterou nemáme – text proto uvádí porodnost na 1 000 obyvatel. Pořadí podle velikosti se počítá v REGIONU a v ČR.
