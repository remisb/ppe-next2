import type { Guide } from './guide'

const who = { admin: 'administratoriams', manager: 'vadovams', employee: 'darbuotojo rolei' } as const

export const lt: Guide = {
  title: 'Naudotojo vadovas',
  lede: 'Programa registruoja darbuotojams išduotus darbo drabužius ir apsaugos priemones. Paruošiate užsakymą ir pažymite jį kaip užsakytą. Gavęs prekes, darbuotojas patvirtina gavimą, o programa išsaugo užrakintą įrašą anglų ir rusų kalbomis. Ji taip pat registruoja įmonės SIM, įrangą ir baldus bei tai, pas ką yra kiekvienas daiktas.',
  language: 'Vadovo kalba',
  device: 'Įrenginys',
  devices: { phone: 'Telefonas', tablet: 'Planšetė', desktop: 'Kompiuteris' },
  contents: 'Turinys',
  key: 'Klavišas',
  does: 'Ką daro',
  onlyFor: (roles) => `Tik ${roles.map((r) => who[r]).join(' ir ')}`,
  sections: [
    {
      id: 'sign-in',
      title: 'Prisijungimas',
      blocks: [
        {
          ol: [
            'Atidarykite **workwear.gavort.nl** ir prisijunkite savo el. paštu ir slaptažodžiu.',
            {
              text: 'Pirmasis ekranas priklauso nuo jūsų rolės:',
              items: [
                { text: 'administratoriai pradeda ekrane **Programos** – visos jų rolių atveriamos programos; darbo drabužių programa atsidaro ekrane **Suvestinė**;', roles: ['admin'] },
                { text: 'vadovai – ekrane **Programos**; darbo drabužių programa atsidaro ekrane **Vadovo suvestinė**;', roles: ['manager'] },
                { text: 'darbuotojo rolė – ekrane **Darbuotojo suvestinė**.', roles: ['employee'] },
              ],
            },
          ],
        },
        { p: 'Apatinėje juostoje yra **Pradžia**, **Užsakymai**, **Užsakyti** ir **Žmonės**. Mygtuke **Daugiau** – visa kita: kiti skyriai, **Paieška**, **Pagalba**, jūsų paskyra ir **Atsijungti**.', devices: ['phone'] },
        { p: 'Juostoje kairėje yra visi skyriai, viršuje – **Paieška**. **Pagalba**, jūsų paskyra ir **Atsijungti** yra jos apačioje.', devices: ['tablet'] },
        { p: 'Šoninėje juostoje yra visi skyriai ir **Ieškoti…** (`⌘K`). **Užsakymai**, **Prekių katalogas** ir **Prekių rinkiniai** išvardyti po **Darbo drabužiai**. Pasirinkę **Darbo drabužiai**, juos paslėpsite arba parodysite; kol jie paslėpti, rodomas patvirtinimo laukiančių užsakymų skaičius. **Pagalba**, **Spartieji klavišai**, jūsų paskyra ir **Atsijungti** yra jos apačioje.', devices: ['desktop'] },
        { p: 'Kiekviename ekrane viršutinė juosta su ekrano pavadinimu ir mygtukais slenkant lieka matoma. Joje esantis **⋯** turi rečiau naudojamus ekrano veiksmus, o telefone – ir netilpusius mygtukus.' },
        { p: 'Pažymėjus **Likti prisijungus**, šiame įrenginyje liekate prisijungę ir uždarę programėlę ar perkrovę įrenginį – iki 30 dienų arba kol jo nenaudojate 14 dienų. Bendrame kompiuteryje varnelę nuimkite: būsite atjungti uždarius naršyklę ir ne vėliau kaip po 12 valandų.' },
        { p: '**Atsijungti** užbaigia prisijungimą šiame įrenginyje. Pakeitus slaptažodį, kiti jūsų įrenginiai atjungiami. Jei administratorius atkuria jūsų slaptažodį ar išjungia paskyrą, esate atjungiami visur.' },
        {
          shots: [
            { name: 'sign-in', alt: 'Prisijungimo ekranas su el. paštu, slaptažodžiu ir „Likti prisijungus“', phone: true },
            { name: 'sign-in-dark', alt: 'Tas pats ekranas su tamsia tema', phone: true },
          ],
        },
      ],
    },
    {
      id: 'launcher',
      title: 'Programų sąrašas',
      roles: ['admin', 'manager'],
      blocks: [
        {
          p: '**Programos** rodo visas jūsų rolių atveriamas programas didelėmis plytelėmis, grupėmis: **Darbo drabužiai ir AAP**, **Įmonės turtas**, **Žmonės ir brigados** ir **Administravimas**. Kai kurios plytelės atveria vieną programos ekraną, pvz., **Kurti užsakymą** ar **SIM kortelės**. Jei turite daugiau nei vieną programą, prisijungę pradedate čia.',
        },
        { p: 'Kad grįžtumėte, pasirinkite **Programos** skiltyje **Daugiau** – ir darbo drabužių programoje, ir Administravime.', devices: ['phone'] },
        { p: 'Kad grįžtumėte, pasirinkite **Programos** juostos apačioje – ir darbo drabužių programoje, ir Administravime.', devices: ['tablet'] },
        { p: 'Kad grįžtumėte, pasirinkite **Programos** šoninės juostos apačioje – ir darbo drabužių programoje, ir Administravime – arba suraskite **Programų sąrašas** su `⌘K`.', devices: ['desktop'] },
        { p: 'Programoje „Skenuoti SIM“ tai tinklelio piktograma viršuje.' },
        {
          p: 'Rašykite į **Ieškoti programų ir ekranų**, kad liktų plytelės su tuo pavadinimu ar grupe; `Enter` atveria pirmąją. Plytelė atveria savo programą čia pat. Plytelė su ↗ – kita svetainė su savu prisijungimu, pvz., **PPE Crew**; ji atsidaro naujame skirtuke. Ženklelis ant plytelės nurodo jos etapą, pvz., **Bandoma**.',
        },
        { p: 'Grupės kairėje rodo po vieną grupę arba jūsų **Prisegtos** plyteles. `⌘K` arba `/` perkelia žymeklį į paiešką.', devices: ['desktop'] },
        {
          p: '**⋯** ant plytelės parodo, kur ji veikia, ir jos adresą, su **Atidaryti** ir **Prisegti**. Prisegtos plytelės rodomos pirmos, skiltyje **Prisegtos**, kiekviename įrenginyje, kuriame prisijungiate; **Atsegti** pašalina. Skiltyje **Neseniai atidarytos** – programos, kurias paskutines atidarėte šiame įrenginyje.',
        },
        {
          p: 'Programos **⋯** dar turi **Atsiliepimas**: praneškite jos komandai, kaip sekėsi – **Veikia gerai**, **Neaišku** ar **Kažkas sugedo** – ir ką bandėte padaryti. Administratoriai juos skaito skiltyje **Programų tvarkymas**.',
        },
        { shots: [{ name: 'launcher', alt: 'Programų sąrašas: programos ir nuorodos grupėmis, su paieška' }] },
        {
          p: 'Dar bandomos programos, **Prototipas** ir **Kuriama**, rodomos tik turintiems rolę **Bandytojai**, kai jie įjungia **Rodyti bandomas programas**.',
        },
        {
          p: 'Kai kurios programos, pvz., „Skenuoti SIM“, turi versijas. **Stabili** – ta, kuria naudojasi visi; bandytojams, kol bandoma nauja versija, gali būti siūlomos ir **Beta** bei **Peržiūra**. Kai programa jums turi daugiau nei stabilią versiją, jos **⋯** turi **Versijos**: pasirinkite vieną, ir programa jums nuo tol atsidarys joje, net iš žymės ar kitos programos nuorodos, o plytelė tai parodys. Programos viršuje juosta rašo **Naudojate: Beta** ir versiją; ten galite perjungti versiją arba pasirinkti **Grįžti į stabilią**.',
        },
        {
          p: 'Jei prisegtų programų ar pasirinktos versijos išsaugoti nepavyksta, programų sąrašas grąžina viską kaip buvo ir tai praneša: **Nepavyko išsaugoti prisegtų programų.** Po akimirkos bandykite dar kartą.',
        },
      ],
    },
    {
      id: 'dashboard',
      title: 'Suvestinė',
      blocks: [
        { p: 'Viršuje rodomi patvirtinimo laukiantys užsakymai, šio mėnesio išlaidos ir artėjantys pakeitimai.', roles: ['admin'] },
        { p: '**Reikia jūsų dėmesio** rodo, ką daryti toliau, pradedant skubiausiais darbais. Kiekvienoje eilutėje yra jos užduoties mygtukas:', roles: ['admin'] },
        {
          ul: ['pavėluota prekė – **Užsakyti vėl**;', 'nepatvirtintas užsakymas – **Siųsti nuorodą**;', 'trūkstamas dydis – **Pridėti dydžius**;', 'prekė be kainos – **Taisyti**.'],
          roles: ['admin'],
        },
        { p: 'Kortelė **Atsarginės kopijos** rodo, ar duomenų bazė kopijuojama. Pasirinkite ją, kad **Administravime** atidarytumėte **Atsarginės kopijos**.', roles: ['admin'] },
        { shots: [{ name: 'dashboard', alt: 'Suvestinė: rodikliai ir sąrašas „Reikia jūsų dėmesio“' }], roles: ['admin'] },
        {
          p: '**Vadovo suvestinė** skirta prekėms, kainoms ir pirkimams: kas užsakyta, išlaidos pagal prekes, kokius pakeitimus teks pirkti, naujausi kainų pokyčiai, kas kataloge ir rinkiniuose trukdo užsakyti, ir kokių dydžių laikyti atsargų.',
          roles: ['manager'],
        },
        {
          p: '**Darbuotojo suvestinė** prasideda nuo to, ką reikia padaryti: jūsų užsakymai, dar laukiantys darbuotojo patvirtinimo (**Siųsti nuorodą**), keistinos prekės ir darbuotojai, kuriems trūksta dydžio. Žemiau – jūsų užsakymai pagal mėnesius ir neseniai išduoti.',
          roles: ['employee'],
        },
        { p: 'Jei turite daugiau nei vieną rolę, **Suvestinės** viršuje perjungia jūsų suvestines.' },
      ],
    },
    {
      id: 'create',
      title: 'Užsakymo kūrimas',
      blocks: [
        {
          ol: [
            { text: 'Palieskite **Užsakyti** apatinėje juostoje.', devices: ['phone'] },
            { text: 'Skyriuje **Užsakymai** viršuje pasirinkite **Kurti užsakymą**.', devices: ['tablet', 'desktop'] },
            'Lauke **Kam skirta** įveskite darbuotojo vardo dalį. Naujam darbuotojui pasirinkite **+ Naujas darbuotojas**.',
            {
              text: 'Pridėkite prekes:',
              items: ['**Prekių rinkinys** vienu paspaudimu prideda visą komplektą.', { text: '**Pridėti prekę** prideda vieną prekę.', devices: ['phone', 'tablet'] }, { text: '**Pridėti prekę** prideda vieną prekę. Paspaudę `/`, pereisite į šį lauką.', devices: ['desktop'] }],
            },
            {
              text: 'Patikrinkite kiekvienos eilutės dydį ir kiekį:',
              items: ['Dydžiai imami iš darbuotojo išsaugotų dydžių. Drabužių dydis renkamas raide, pvz., `S (44–46)`.', 'Kol nepasirinkti visi trūkstami dydžiai, užsakyti negalima.', 'Jei pasirinksite kitą dydį nei išsaugotas darbuotojo, programa paklaus **Pasirinktas kitas dydis. Išsaugoti jį darbuotojo profilyje?** **Išsaugoti** – dydis bus naudojamas ir būsimiems užsakymams; **Praleisti dydžio atnaujinimą** – tik šiam užsakymui.'],
            },
            { text: 'Ekrano apačios juostoje palieskite **Peržiūrėti**. Joje matyti ir eilučių skaičius, ir suma.', devices: ['phone', 'tablet'] },
            { text: 'Dešinėje esančiame skydelyje pasirinkite **Peržiūrėti ir pažymėti kaip užsakytą** arba paspauskite `⌘/Ctrl` `Enter`.', devices: ['desktop'] },
          ],
        },
        { p: 'Kol dirbate, šis įrenginys saugo užsakymo juodraštį; **⋯ → Išvalyti užsakymą…** viršuje jį ištrina, prieš tai paklausęs. **Kopijuoti į WhatsApp** (žinutė tiekėjui) yra peržiūroje.' },
        { shots: [{ name: 'create-order', alt: 'Užsakymo kūrimas: pasirinktas darbuotojas, pritaikytas rinkinys ir dydžiai' }] },
      ],
    },
    {
      id: 'review',
      title: 'Peržiūra ir „Pažymėti kaip užsakytą“',
      blocks: [
        {
          ol: [
            'Patikrinkite eilutes ir bendrą sumą.',
            'Pasirinkite **Pažymėti kaip užsakytą**. Užsakymo būsena tampa **Užsakyta**, ir jo nebegalima keisti. Programa kartu sukuria darbuotojo patvirtinimo nuorodą.',
            'Nusiųskite darbuotojui nuorodą: **Siųsti nuorodą per WhatsApp** arba **Kopijuoti nuorodą**. Nuoroda galioja 7 dienas ir rodoma tik vieną kartą.',
          ],
        },
        { p: 'Jei darbuotojas pasirašys popieriuje, vietoj to pasirinkite **Spausdinti įrašą**.' },
        { p: '**Kopijuoti į WhatsApp** peržiūroje nukopijuoja žinutę tiekėjui. Kai administratorius **Administravime**, ekrane **Nustatymai**, yra nurodęs tiekėjo WhatsApp grupę, programa pasiūlo ją atidaryti: įklijuokite žinutę ten.' },
        {
          shots: [
            { name: 'review', alt: 'Užsakymo peržiūros langas' },
            { name: 'ordered', alt: 'Užsakytas užsakymas su patvirtinimo nuoroda' },
          ],
        },
      ],
    },
    {
      id: 'confirm',
      title: 'Darbuotojas patvirtina',
      blocks: [
        {
          ol: [
            'Darbuotojas atidaro nuorodą. Paskyros jam nereikia.',
            'Jis peržiūri prekes, jų kainas ir bendrą sumą anglų arba rusų kalba (**EN / RU**). Puslapis atsidaro darbuotojo pageidaujama kalba, jei tai anglų ar rusų; lietuviškai jis nerodomas.',
            'Jis pažymi sutikimą ir paspaudžia **Confirm receipt** (**Подтвердить получение**). Užsakymo būsena tampa **Išduota**.',
          ],
        },
        { shots: [{ name: 'confirm-phone', alt: 'Patvirtinimo puslapis telefone', phone: true }] },
      ],
    },
    {
      id: 'orders',
      title: 'Užsakymai',
      blocks: [
        { p: '**Užsakymuose** – visi pateikti užsakymai. **Kurti užsakymą** viršuje pradeda naują; telefone – **Užsakyti** apatinėje juostoje.' },
        {
          p: '**Visi**, **Užsakyta** ir **Išduota** filtruoja užsakymus pagal būseną; užvedę žymeklį ant vieno, matysite, ką jis skaičiuoja. Taip pat galima filtruoti pagal darbuotoją ir datą. Spustelėjus įrašo numerį, užsakymas atsidaro šalia sąrašo. `J` ir `K` pereina tarp užsakymų, o `Esc` užsakymą uždaro.',
          devices: ['desktop'],
        },
        { p: '**Visi**, **Užsakyta** ir **Išduota** filtruoja užsakymus pagal būseną. Taip pat galima filtruoti pagal darbuotoją ir datą. Palieskite užsakymą, kad jį atidarytumėte; rodyklė **←** jo viršuje grąžina į sąrašą.', devices: ['tablet'] },
        { p: '**Visi**, **Užsakyta** ir **Išduota** filtruoja užsakymus pagal būseną. Darbuotojo paieška visada virš sąrašo; mygtuke **Filtrai** – **Data**. Rikiavimo mygtukas virš užsakymų nurodo jų tvarką žodžiais, pavyzdžiui, **Data, naujausi pirmi**: pasirinkite jį, kad rikiuotumėte pagal kitą stulpelį arba apverstumėte tvarką. Palieskite užsakymą, kad jį atidarytumėte; rodyklė **←** jo viršuje grąžina į sąrašą. Jo numeris ir veiksmai slenkant lieka viršuje.', devices: ['phone'] },
        {
          p: '**Data** iš pradžių rodo **Visos datos**; vietoj to galite pasirinkti **Paskutinės 7 dienos**, **Šis mėnuo** arba **Praėjęs mėnuo**. **Pasirinktas laikotarpis…** jo vietoje atveria **Nuo** ir **Iki**: **Taikyti** padaro tą laikotarpį rodomu pasirinkimu, pavyzdžiui, **2026.09.01 – 2026.09.30**, o **Atšaukti** palieka filtrą kaip buvo. Norėdami jį pakeisti, vėl pasirinkite **Pasirinktas laikotarpis…**.',
        },
        {
          p: 'Kiekvienas datos laukas, čia ir kitur, priima datą taip, kaip ją rašo jūsų kalba: **2026.10.15**. Rinkite skaitmenis, o skyrikliai atsiras patys. Tuščiame lauke, vos pradėjus rinkti, pirmiausia įrašomi einamieji metai; jei reikia kitų, įrašykite juos ant viršaus. Arba pasirinkite kalendorių šalia lauko ir pažymėkite dieną: dienos, kurių pasirinkti negalima, pavyzdžiui, **Iki** anksčiau nei **Nuo**, yra pilkos. Neegzistuojanti data atmetama, ir **Taikyti** laukia, kol ji bus ištaisyta.',
        },
        { shots: [{ name: 'date-picker', alt: 'Pasirinktas laikotarpis, atvertas virš filtro „Data“, su kalendoriumi „Nuo“' }] },
        { p: 'Užsakymo veiksmai yra juostoje po jo numeriu: pagrindinis – su žodžiais, toliau piktogramos, tada **⋯**. Užveskite žymeklį ant piktogramos, kad pamatytumėte jos pavadinimą; jutikliniame ekrane **⋯** jas išvardija ir pavadinimais. Užsakymas, kurio būsena **Užsakyta**, turi šiuos:' },
        {
          ul: [
            '**Sukurti patvirtinimo nuorodą** (kai vietos mažai, **Sukurti nuorodą**) sukuria naują nuorodą darbuotojui ir parodo ją žemiau su **Kopijuoti nuorodą** ir **Siųsti nuorodą per WhatsApp**. Tada mygtukas tampa **Patvirtinimo nuoroda** – juo nuorodą galima paslėpti ir vėl parodyti. Išėjus iš užsakymo nuoroda neberodoma; nauja nuoroda pakeičia senąją.',
            'Spausdintuvas, **Spausdinti užsakymą**, atspausdina užsakymo įrašą, kurį darbuotojas pasirašo.',
            'Parašas, **Pažymėti kaip pasirašytą ir išduotą**, pažymi, kad darbuotojas pasirašė atspausdintą įrašą. Programa pirma paklausia; tada užsakymas tampa **Išduota**, o šalia būsenos atsiranda žalias ženkliukas **Pasirašyta**.',
            '**⋯ → Kopijuoti į WhatsApp** dar kartą nukopijuoja užsakymo žinutę tiekėjui, taip pat ir **Išduota** užsakyme.',
          ],
        },
        { p: '**⋯ → Ištrinti užsakymą…** pašalina užsakymą, pvz., bandomąjį. Prieš tai programa paklausia.', roles: ['manager'] },
        { p: 'Užsakymo **Pakeitimai** rodo, kas jam nutiko ir kas tai padarė: užsakyta, sukurta ar atidaryta nuoroda, išduota. Iš pradžių jie suskleisti; pasirinkite **Pakeitimai**, kad juos atidarytumėte.' },
        { shots: [{ name: 'history', alt: 'Užsakymai su atidarytu užsakymu' }] },
      ],
    },
    {
      id: 'record',
      title: 'Išdavimo įrašas',
      blocks: [
        { p: 'Užsakymas, kurio būsena **Išduota**, turi užrakintą įrašą anglų ir rusų kalbomis (Items Given Record / Акт выдачи). Atidarykite jį mygtuku **Peržiūrėti užsakymą**.' },
        {
          ul: [
            '**Spausdinti įrašą** atspausdina jį viename A4 lape; užsakyme tą patį daro spausdintuvas, **Spausdinti užsakymą**.',
            '**Atsisiųsti PDF** išsaugo jį kaip PDF failą.',
            '**Siųsti per WhatsApp** jį išsiunčia.',
          ],
        },
        { p: 'Datos įraše ir Įmonės turto atspausdintuose bei PDF išdavimo aktuose rašomos **2026 10 15**, visomis kalbomis vienodai.' },
        { shots: [{ name: 'record', alt: 'Dvikalbis išdavimo įrašas' }] },
      ],
    },
    {
      id: 'employees',
      title: 'Žmonės',
      blocks: [
        { p: 'Sąraše matyti visi programoje esantys žmonės, kiekvieno dydžiai ir pastabos; tie, kuriems trūksta dydžio, pažymėti. Ilga pastaba sutrumpinama iki vienos eilutės; visą ją matysite atidarę darbuotoją. Skirtukai virš sąrašo pasirenka, kas rodoma: **Visi**, **Dirbantys**, **Kandidatai**, **Buvę**, **Migris** ir, kai kuriam nors trūksta dydžio, **Trūksta dydžio**. Pirmiausia rodomi naujausiai pridėti žmonės. Norėdami rikiuoti pagal kitą stulpelį, pasirinkite jo antraštę arba rikiavimo mygtuką virš sąrašo, kai antraštės paslėptos; trečią kartą pasirinkus tą pačią antraštę grįžtama į **Naujausi pirmiau**.', devices: ['phone', 'tablet'] },
        { p: 'Sąraše matyti visi programoje esantys žmonės, kiekvieno įmonė, kodas ir pastabos; tie, kuriems trūksta dydžio, pažymėti šalia vardo, o jų dydžiai – jų įraše. Ilga pastaba sutrumpinama iki vienos eilutės; visą ją matysite užvedę žymeklį arba atidarę darbuotoją. Skirtukai virš sąrašo pasirenka, kas rodoma: **Visi**, **Dirbantys**, **Kandidatai**, **Buvę**, **Migris** ir, kai kuriam nors trūksta dydžio, **Trūksta dydžio**; užvedę žymeklį ant skirtuko, matysite, ką jis rodo. Pirmiausia rodomi naujausiai pridėti žmonės. Norėdami rikiuoti pagal kitą stulpelį, pasirinkite jo antraštę arba rikiavimo mygtuką virš sąrašo, kai antraštės paslėptos; trečią kartą pasirinkus tą pačią antraštę grįžtama į **Naujausi pirmiau**.', devices: ['desktop'] },
        {
          p: 'Iš sąrašo **Žmonės** darbuotojas atidaromas šalia jo: `J` ir `K` pereina prie kito ar ankstesnio, `Esc` uždaro. Iš bet kur kitur, pavyzdžiui, iš užsakymo, jo turimos SIM ar daikto, **Reikia pakeisti**, suvestinės ar **Paieška** rezultatų, atsiveria **darbuotojo puslapis**: tas pats įrašas per visą ekrano plotį, kairėje – kas jam išduota ir ką jis turi, dešinėje – jo dydžiai, nuotraukos ir dokumentai. Nuoroda virš vardo, pavyzdžiui, **← WE-000010**, grąžina ten, iš kur atėjote. Šalia sąrašo jo puslapį atveria ir **Atidaryti puslapį**, taip pat sąraše esantis vardas, atidarytas naujame skirtuke.',
          devices: ['desktop'],
        },
        {
          p: 'Iš sąrašo **Žmonės** darbuotojas atidaromas vietoje sąrašo, o rodyklė **←** viršuje grąžina į sąrašą. Iš bet kur kitur, pavyzdžiui, iš užsakymo, jo turimos SIM ar daikto, **Reikia pakeisti**, suvestinės ar **Paieška** rezultatų, atsiveria **darbuotojo puslapis**, o jo **←** grąžina ten, iš kur atėjote.',
          devices: ['phone', 'tablet'],
        },
        { p: 'Prie kiekvieno darbuotojo rodoma:' },
        { ul: ['**Dydžiai** ir **Pageidaujama kalba**, kiekvienas su savo mygtuku **Redaguoti**;', '**Išduotos prekės**: visos išduotos prekės su naudojimo trukme ir pakeitimo data;', '**Užsakyta, dar neišduota**: dar neišduoti užsakymai;', 'įmonės turtas, kurį jis turi ir turėjo: **Išduotos SIM** ir **Įranga**;', '**Pakeitimai**: kas ir kada keitė jo duomenis ar dydžius.'] },
        { p: 'Skiltys po dydžiais iš pradžių suskleistos, o jų pavadinimuose nurodyta, kiek jose įrašų; pasirinkite pavadinimą, kad skiltį atidarytumėte ar suskleistumėte.' },
        { p: '**Redaguoti** prie **Dydžiai** paverčia dydžius laukais tiesiog čia: **Išsaugoti** išsaugo juos būsimiems užsakymams, **Atšaukti** palieka, kaip buvo. Raudonas **Trūksta** atidaro to dydžio lauką. Pageidaujama kalba keičiama taip pat.' },
        {
          p: 'Žyma **Migris** šalia vardo rodo, kaip sekasi su žmogaus dokumentais Migris, Lietuvos migracijos informacinėje sistemoje. Dar nepateiktas kandidatas turi pilką **Migris**. Laukiant atsakymo ji rodo savaites nuo pateikimo pusės savaitės žingsniu, pvz., **Migris 2,5 sav.**: iki 4 savaičių žalia, nuo 4 iki 4,5 geltona, nuo 5 raudona. Gavus atsakymą žyma dingsta, kol iki leidimo pabaigos lieka 60 dienų: tada ji rodo **Migris: baigiasi** ir dieną, o praėjus – **Migris: baigėsi**. Užveskite žymeklį ant žymos arba bakstelėkite ją: matysite pateikimo dieną, laukimo trukmę, **Orientacinę sprendimo datą** (pateikimas plius 28 dienos) arba, jai praėjus, kiek **Vėluojama**, atsakymą, dieną **Galioja iki** ir pastabas. Sąraše **Žmonės** ta pati žyma rodoma po vardo.',
        },
        {
          p: 'Meniu **Veiksmai** pasirinkus **Pateikti į Migris…** įrašoma diena, kai dokumentai pateikti, bet kuriam žmogui: kandidatui arba darbuotojui, kurio leidimas baigiasi ir kuris prašo jį pratęsti. Būsena tampa **Laukiama**. Tada **Atnaujinti Migris…** įrašo Migris atsakymą: būseną, atsakymo dieną (pasirinkus atsakymą įrašoma šiandiena) ir pastabas, o su **Patvirtinta** – leidimo dieną **Galioja iki**. Pateikus dar kartą viskas pradedama iš naujo: būsena vėl **Laukiama**, atsakymas ir pastabos išvalomi, bet leidimo diena **Galioja iki** išlieka iki naujo patvirtinimo. Leidimas, kuris baigiasi per 60 dienų, rodomas ir skiltyje **Reikia dėmesio** su **Pateikti į Migris…**.',
        },
        {
          p: 'Sąrašas **Žmonės** atsidaro skirtuke **Visi**: visi – darbuotojai, kandidatai ir buvę darbuotojai, kandidatai ir buvę darbuotojai pažymėti. **Dirbantys** rodo šiuo metu dirbančius. **Migris**, po **Buvę**, rodo laukiančius Migris atsakymo ir tuos, kurių leidimas baigiasi ar baigėsi; skubiausi pirmi. Žmogus iš jo dingsta, kai **Atnaujinti Migris…** įrašo **Patvirtinta** arba **Atmesta** ir Migris atsakymo dieną, o leidimas galioja ilgiau nei 60 dienų.',
        },
        { p: 'Viršuje **Naujas užsakymas** pradeda užsakymą šiam darbuotojui. Pieštukas, **Redaguoti duomenis**, keičia jo vardą, kodą ir pastabas; po **⋯** yra **Sujungti su…** ir **Ištrinti darbuotoją…**.', roles: ['admin', 'manager'] },
        { p: '**Naujas užsakymas** viršuje pradeda užsakymą šiam darbuotojui.', roles: ['employee'] },
        { p: 'Darbuotojo, kuris dar turi įmonės turto, ištrinti negalima: išėjus iš darbo, niekas negrąžinama savaime. Pirmiausia užregistruokite grąžinimą.', roles: ['admin', 'manager'] },
        {
          p: 'Prieš pridėdama žmogų, programa patikrina, ar jo jau nėra: tas pats vardas su žodžiais kita tvarka, be diakritinių ženklų ar kita abėcėle, arba vardas, kuris skiriasi viena ar dviem raidėmis. Tada lange **Pridėti darbuotoją** rodoma **Šis žmogus galbūt jau yra darbuotojas**. **Naudoti šį darbuotoją** atveria tą darbuotoją arba ekrane **Kurti užsakymą** pasirenka jį užsakymui. Jei tai kitas žmogus, **Pridėti kaip naują darbuotoją** vis tiek jį prideda.',
        },
        { shots: [{ name: 'duplicate-warning', alt: 'Lange „Pridėti darbuotoją“ įspėjama, kad žmogus galbūt jau yra darbuotojas' }] },
        {
          p: 'Kai vienas žmogus turi du įrašus, ekrane **Žmonės** virš sąrašo rodoma, kurie du darbuotojai gali būti tas pats žmogus. **Peržiūrėti** atveria jiems langą **Sujungti darbuotojus**; **Ne tas pats žmogus** nustoja apie šiuos du klausti. Taip pat galite pasirinkti **Sujungti su…** po **⋯** darbuotojo puslapyje.',
          roles: ['admin', 'manager'],
        },
        {
          ol: [
            'Eilutėje **Palikti įrašą** pasirinkite, kurį įrašą palikti. Kitas pašalinamas.',
            'Kiekvienoje eilutėje pasirinkite, kurią reikšmę palikti: vardą, kodą, ūgį, dydžius ir pageidaujamą kalbą. Paliekamos abiejų įrašų pastabos.',
            'Patikrinkite, kas pereina į paliktą įrašą: jo užsakymai, įmonės turtas ir nuotraukos. Kvituose ir pasirašytose formose lieka vardas, su kuriuo jie pasirašyti.',
            'Pasirinkite **Sujungti darbuotojus**. Programa pirma paklausia: sujungimo atšaukti negalima.',
          ],
          roles: ['admin', 'manager'],
        },
        {
          p: 'Įrašas su asmens dokumentais visada paliekamas. Nuorodos į pašalintą įrašą atveria paliktą įrašą, o jo **Pakeitimai** rodo abiejų įrašų istoriją.',
          roles: ['admin', 'manager'],
        },
        { shots: [{ name: 'merge-employees', alt: 'Langas „Sujungti darbuotojus“: paliekamas įrašas ir kiekvienos eilutės reikšmė' }], roles: ['admin', 'manager'] },
        {
          shots: [
            { name: 'employees', alt: 'Žmonių sąrašas' },
            { name: 'employee', alt: 'Iš darbuotojų sąrašo atidarytas darbuotojas su išduotomis prekėmis' },
          ],
        },
        { shots: [{ name: 'employee-page', alt: 'Darbuotojo puslapis: išduotos prekės šalia jo dydžių, nuotraukų ir dokumentų' }], devices: ['desktop'] },
      ],
    },
    {
      id: 'catalogue',
      title: 'Prekių katalogas ir prekių rinkiniai',
      blocks: [
        {
          p: 'Kiekviena katalogo prekė turi kainą, naudojimo laikotarpį ir dydžių grupę. Užsakymuose rodoma ir sumuojama ši kaina. Prekės be kainos ar naudojimo laikotarpio užsakyti negalima. Pakeitus kainą, esami užsakymai nesikeičia.',
        },
        { p: 'Prekė gali turėti ir **Pirkimo kainą** – kiek mokame tiekėjui. Ji neprivaloma, užsakyti jos nereikia, o užsakymuose ji nerodoma. Atidarytoje prekėje matyti abi kainos ir kaip jos keitėsi, o jos **Pakeitimai**, iš pradžių suskleisti, rodo, kas ir kada keitė prekę.' },
        { p: 'Prekė gali nurodyti savo **Tiekėją** – įmonę, iš kurios ji perkama. Atidarytoje prekėje jis matyti, arba rašoma **Tiekėjas nenurodytas**.' },
        {
          p: 'Spustelėjus prekę, ji atsidaro šalia sąrašo. `J` ir `K` pereina tarp prekių, o `Esc` prekę uždaro. Prekė be kainos ar naudojimo laikotarpio pažymėta **Neužpildyta**; užvedę žymeklį ant žymos, matysite, ko trūksta.',
          devices: ['desktop'],
        },
        {
          p: 'Palieskite prekę, kad ją atidarytumėte; rodyklė **←** viršuje grąžina atgal. Prekė be kainos ar naudojimo laikotarpio pažymėta **Neužpildyta**; atidarę ją matysite, ko trūksta.',
          devices: ['phone', 'tablet'],
        },
        { p: 'Prekių rinkinys – tai prekių komplektas su numatytais kiekiais. Ekrane „Kurti užsakymą“ jį pritaikote vienu paspaudimu. **Prekių rinkiniai** pirmiausia rodo naujausius rinkinius.' },
        { p: 'Prekes kuriate ir keičiate ekrane **Prekių katalogas**, o komplektus – ekrane **Prekių rinkiniai**.', roles: ['admin', 'manager'] },
        { p: 'Languose **Pridėti prekę** ir **Redaguoti prekę** pasirinkite **Tiekėją** iš sąrašo, kurį administratoriai tvarko **Administravime**, ekrane **Tiekėjai**, arba **Tiekėjas nenurodytas**. Ten ištrynus tiekėją, jo prekės lieka be tiekėjo.', roles: ['admin', 'manager'] },
        {
          shots: [
            { name: 'catalogue', alt: 'Prekių katalogas' },
            { name: 'item-sets', alt: 'Prekių rinkiniai' },
          ],
        },
      ],
    },
    {
      id: 'export',
      title: 'Sąrašo eksportas',
      blocks: [
        {
          p: '**Eksportuoti** išsaugo sąrašą kaip failą skaičiuoklei: **Excel (.xlsx)** arba **CSV**. Šis mygtukas yra ekranų **Užsakymai**, **Žmonės**, **Prekių katalogas**, **SIM kortelės** ir **Įranga** viršuje. Ekranuose **Prekių rinkiniai**, **Reikia pakeisti** ir darbuotojo **Išduotos prekės** jis iš karto atveria langą **Eksportuoti** su visomis eilutėmis.',
        },
        {
          p: '**Eksportuoti** rodomas tik tada, kai bent viena jūsų rolė turi teisę **Eksportuoti duomenis**. Ją turi **Administratorius**, **Vadovas** ir **Darbuotojas**, o administratorius gali ją suteikti kitoms rolėms ekrane **Rolės ir teisės**. Be jos jokiame sąraše **Eksportuoti** nėra.',
        },
        {
          p: 'Sąrašo viršuje pasirinkite **Eksportuoti**. Šalia eilučių atsiranda žymimieji langeliai, o juosta virš sąrašo nurodo, ką darote ir kiek eilučių pažymėta, pavyzdžiui, **Eksportuoti: Žmonės · Pažymėta 3**. Kol ji rodoma, spustelėjus eilutę ji pažymima, o ne atidaroma, o pačios eilutės mygtukai paslepiami. Langelis stulpelio viršuje pažymi visas rodomas eilutes.',
          devices: ['tablet', 'desktop'],
        },
        {
          p: 'Viršuje atidarykite **⋯** ir pasirinkite **Eksportuoti**. Kiekviena eilutė kairėje gauna žymimąjį langelį, o juosta apačioje nurodo, kiek pažymėta. Kol ji rodoma, palietus eilutę ji pažymima, o ne atidaroma.',
          devices: ['phone'],
        },
        {
          ul: [
            '**Eksportuoti 3…** eksportuoja jūsų pažymėtas eilutes.',
            '**Eksportuoti visas 142…** eksportuoja visas eilutes, kurias palieka skirtukas ir paieška. Ekranuose **Užsakymai**, **SIM kortelės** ir **Įranga**, kurie rodo po puslapį, tai **Eksportuoti visas 70 atitinkančias…**: visi puslapiai, atitinkantys filtrus.',
            '**Atšaukti** išeina nieko neeksportavus, ir žymimieji langeliai dingsta.',
          ],
        },
        { p: 'Išeiti galima ir `Esc`.', devices: ['desktop'] },
        {
          p: 'Lange **Eksportuoti** nurodytos jūsų pasirinktos eilutės, pavyzdžiui, **Pažymėta: 3**; **Keisti** grąžina į sąrašą pasirinkti iš naujo. Pažymėkite norimus stulpelius (ekrane rodomi jau pažymėti), pasirinkite **Excel (.xlsx)** arba **CSV**, tada **Eksportuoti (3)**. Failas, pavyzdžiui, `Žmonės 2026-11-20.xlsx`, atsisiunčiamas su eilutėmis sąrašo tvarka ir stulpelių pavadinimais jūsų kalba. Jame tik tai, ką matote ekrane.',
        },
        { p: '**Administravime** tas pats **Eksportuoti** yra ekranuose **Naudotojai**, **Rolės ir teisės**, **Tiekėjai**, **Įmonės**, **Programų tvarkymas**, taip pat **Saugos** skirtuke **Prisijungę įrenginiai** ir **Sistemos** skirtuke **Klaidos**.', roles: ['admin'] },
      ],
    },
    {
      id: 'share',
      title: 'Kelių darbuotojų bendrinimas',
      blocks: [
        {
          p: 'Norėdami nusiųsti kelių žmonių duomenis kam nors už programos ribų, pavyzdžiui, tiekėjui, naudokite langą **Eksportuoti** ekrane **Žmonės**. Skiltyje **Kaip** šalia failų yra du būdai bendrinti iki 10 žmonių: **Kopijuoti kaip tekstą** ir **Bendrinimo nuoroda**.',
        },
        {
          p: 'Ekrano **Žmonės** viršuje pasirinkite **Eksportuoti**, pažymėkite žmones, tada **Eksportuoti 3…**. Pažymėkite stulpelius, kuriuos norite nusiųsti, ir pasirinkite būdą.',
          devices: ['tablet', 'desktop'],
        },
        {
          p: 'Ekrano **Žmonės** viršuje atidarykite **⋯**, pasirinkite **Eksportuoti**, pažymėkite žmones, tada **Eksportuoti 3…**. Pažymėkite stulpelius, kuriuos norite nusiųsti, ir pasirinkite būdą.',
          devices: ['phone'],
        },
        {
          ul: [
            '**Kopijuoti kaip tekstą** nukopijuoja žmones kaip paprastą tekstą, vieną po kito, su eilute kiekvienam stulpeliui, pavyzdžiui, **Avalynės dydis: 43**. Įklijuokite jį į el. laišką arba WhatsApp pokalbį. Programoje niekas neišsaugoma. Jei naršyklė nenukopijuoja, tekstas parodomas pažymėtas, kad nukopijuotumėte patys.',
            '**Bendrinimo nuoroda** sukuria nuorodą, kurią gali atverti kiekvienas ją turintis, neprisijungęs. Suteikite jai **Pavadinimą**, kurį matote tik jūs, pasirinkite, kiek ji galioja (**1 diena**, **7 dienos** arba **30 dienų**), tada **Sukurti nuorodą (3)**. Pasirinkite **Kopijuoti nuorodą** ir ją nusiųskite. Nuoroda parodoma tik šį kartą.',
          ],
        },
        { shots: [{ name: 'share-link', alt: 'Langas „Eksportuoti“ su pasirinkta bendrinimo nuoroda: pavadinimas ir kiek ji galioja' }] },
        {
          p: 'Nuoroda rodo žmones tokius, kokie jie buvo bendrinant, tik su jūsų pažymėtais stulpeliais ir tik tai, ką matote patys. Vėlesni darbuotojo pakeitimai jos nepasiekia.',
        },
        { shots: [{ name: 'shared-page', alt: 'Bendrinimo nuoroda, atverta telefone', phone: true }] },
        {
          p: 'Bendrinti galima iki 10 žmonių; pažymėjus daugiau, langas tai pasako. Bendrinti gali visi. Tas, kurio rolės neleidžia **Eksportuoti duomenis**, ekrano **Žmonės** viršuje mato **Bendrinti**, o ne **Eksportuoti**, ir langas siūlo tik du bendrinimo būdus.',
        },
        {
          p: '**Bendrinimo nuorodos** rodo jūsų bendrintas dar galiojančias nuorodas: pavadinimą, kiek žmonių, kada bendrinote ir iki kada jos galioja. Atidarykite jas per **⋯** ekrano **Žmonės** viršuje arba per **Paiešką**. **Atšaukti** iškart uždaro nuorodą (prieš tai paklausus) ir ištrina joje buvusius duomenis. Pasibaigus laikui nuoroda užsidaro ir pati, o jos duomenys tada ištrinami.',
        },
        { shots: [{ name: 'shared-links', alt: 'Bendrinimo nuorodos su mygtuku „Atšaukti“' }] },
        { p: 'Kiekviena sukurta ir atšaukta nuoroda matoma **Audito žurnale**.', roles: ['admin'] },
      ],
    },
    {
      id: 'assets',
      title: 'Įmonės turtas',
      blocks: [
        {
          p: 'Skyriuje **Įmonės turtas** registruojamos darbuotojams išduodamos įmonės SIM, įranga ir baldai: kur kiekvienas daiktas yra, pas ką jis ir koks aktas pasirašytas jį išduodant. Jame yra du ekranai: **SIM kortelės** ir **Įranga**, kurioje registruojama ir įranga, ir baldai; ją mato tik tie, kam suteikta rolė **Įrangos išdavimai**. Kiekvienas daiktas – atskiras įrašas su savo inventoriaus numeriu, todėl trys vienodi nešiojamieji kompiuteriai yra trys turto vienetai.',
        },
        { p: 'Jį atidarysite per **Daugiau**. Jei matote ir **Įranga**, po juo išvardyti ji ir **SIM kortelės**.', devices: ['phone'] },
        { p: 'Jį atidarysite juostoje kairėje. Jei matote ir **Įranga**, jungiklis ekrano viršuje perjungia ją ir **SIM kortelės**.', devices: ['tablet'] },
        { p: 'Jį atidarysite šoninėje juostoje arba paspaudę `G`, tada `A`. Jei matote ir **Įranga**, ji ir **SIM kortelės** išvardytos po **Įmonės turtas**: pasirinkite vieną, kad atidarytumėte. Pasirinkę **Įmonės turtas**, jas paslėpsite arba parodysite.', devices: ['desktop'] },
        { p: 'Kortelėje **Įmonės turtas** suvestinėje rodomi tie patys skaičiai. Pasirinkite vieną, kad atidarytumėte tą ekraną jo skirtuke.', roles: ['admin', 'manager'] },
        {
          p: 'Skirtukai virš sąrašo skaičiuoja SIM: **Visos**, **Biure** ir **Pas darbuotojus**. Ekrane **Įranga** dar yra **Negrąžinta**; jo skaičiai persidengia, nes negrąžintas daiktas vis dar yra pas darbuotoją. Ieškokite pagal numerį ar darbuotoją, filtruokite pagal vietą, tiekėją ir dokumentus, o įrangą – pagal kategoriją. Pasirinkta SIM ar daiktas atsidaro šalia sąrašo, o siauresniame ekrane – jo vietoje. Abu sąrašai prasideda naujausiai pridėtomis SIM ar daiktais (**Naujausi pirmiau**); stulpelio antraštė ar rikiavimo mygtukas surikiuoja juos kitaip.',
          devices: ['tablet', 'desktop'],
        },
        {
          p: 'Skirtukai virš sąrašo skaičiuoja SIM: **Visos**, **Biure** ir **Pas darbuotojus**. Ekrane **Įranga** dar yra **Negrąžinta**; jo skaičiai persidengia, nes negrąžintas daiktas vis dar yra pas darbuotoją. Ieškokite pagal numerį ar darbuotoją; mygtuke **Filtrai** – vieta, tiekėjas ir dokumentai, o įrangai – kategorija. Palieskite SIM ar daiktą, kad jį atidarytumėte; rodyklė **←** jo viršuje grąžina į sąrašą. Abu sąrašai prasideda naujausiai pridėtomis SIM ar daiktais (**Naujausi pirmiau**); stulpelio antraštė ar rikiavimo mygtukas surikiuoja juos kitaip.',
          devices: ['phone'],
        },
        {
          p: 'SIM **Būsena** – tai, ką patvirtina tiekėjas: **Neaktyvuota**, **Aktyvi** arba **Užblokuota**. Ji nepriklauso nuo to, kur kortelė yra ir pas ką ji: užblokuota kortelė negrąžinama, o grąžinus kortelę jos būsena nesikeičia.',
        },
        { shots: [{ name: 'assets', alt: 'SIM kortelės: skirtukai su skaičiais, paieška ir filtrai, kiekviena SIM su jos turėtoju' }] },
        {
          p: 'Mygtukas **Peržiūrėti PDF** ekrane **SIM kortelės** (telefone – po **⋯**) parodo sąrašą kaip PDF spausdinti: visas SIM, kurias palieka skirtukai, paieška ir filtrai, ne tik pirmą puslapį, sąrašo tvarka. Kiekviename puslapyje nurodytas sąrašas, spausdinimo data ir laikas, filtrai ir tvarka. Jis būna ta **kalba**, kuri pasirinkta jūsų paskyroje, o datos rašomos **2026 10 15**. Peržiūroje **Spausdinti** jį atspausdina, **Atsisiųsti PDF** išsaugo, o **Atidaryti naujame skirtuke** atidaro jūsų naršyklės peržiūros programoje. Jei naršyklė PDF programoje parodyti negali, kaip daugelyje telefonų, ji siūlo du paskutinius.',
        },
        {
          p: '**Pridėti SIM** užregistruoja kortelę, kai ją atsiunčia tiekėjas. Jos SIM Nr., tiekėjas ir inventoriaus numeris (pasiūlomas kitas) reikalingi iš karto; telefono numeris, planas ir negrąžinimo vertė gali palaukti, kol kortelė bus išduodama. Tiekėjas pasirenkamas iš sąrašo, kurį administratorius tvarko **Administravime**, ekrane **Nustatymai**; numatytasis jau pasirinktas. Kol sąrašas tuščias, tiekėją įrašote patys. Ten nustatyta negrąžinimo vertė įrašoma iš anksto; ją galite pakeisti arba ištrinti. Ekrane **Įranga** mygtukas **Pridėti turtą** užregistruoja vieną daiktą: jo pavadinimą ir kategoriją, pagal kurią pasiūlomas numeris, pavyzdžiui, `PC-000003`.',
          roles: ['admin', 'manager'],
        },
        { p: '**Keisti būseną** įrašo tiekėjo patvirtintą būseną. Kortelės ji neaktyvuoja ir neužblokuoja: dėl to rašykite tiekėjui.', roles: ['admin', 'manager'] },
        { p: 'Norėdami pakeisti kelias korteles iš karto, viršuje pasirinkite **Keisti būseną…** (telefone ar kai kortelė atidaryta – po **⋯**), pažymėkite korteles, tada juostoje pasirinkite jų būseną. **Atšaukti** išeina nieko nepakeitus.', roles: ['admin', 'manager'] },
        { p: 'SIM ar daiktas išduodamas trimis žingsniais lange **Išduoti SIM** arba **Išduoti turtą**:', roles: ['admin', 'manager'] },
        {
          ol: [
            'Atidarykite jį ir pasirinkite **Išduoti SIM** arba **Išduoti turtą**. Darbuotojo puslapyje tas pats mygtukas prie skilties **Išduotos SIM** arba **Įranga** pradeda nuo darbuotojo ir parodo, kas yra biure.',
            '**Kam ir kada**: pasirinkite darbuotoją ir išdavimo datą, šiandien arba anksčiau. SIM planas neprivalomas; negrąžinimo vertė yra akte, todėl ji reikalinga.',
            '**Atspausdinkite aktą ir duokite pasirašyti**: **Spausdinti aktą** išspausdina išdavimo aktą iš šio puslapio, neatidarydamas naujo skirtuko, o **Atsisiųsti PDF** išsaugo tą patį aktą failu. Duokite darbuotojui pasirašyti popierinį aktą, tada pažymėkite **Darbuotojas pasirašė atspausdintą aktą**.',
            '**Perduokite SIM** arba **Perduokite daiktą**: pasirinkite **Išduoti SIM** arba **Išduoti turtą**. Tai iš karto įrašo turėtoją, vietą ir pasirašytą aktą.',
          ],
          roles: ['admin', 'manager'],
        },
        {
          p: 'Kiekvienas žingsnis atsiveria, kai baigtas ankstesnis, o eilutė prie mygtuko nurodo, kas liko. Išspausdinus aktą, darbuotojas ir data sutraukiami į vieną eilutę; **Keisti** juos vėl atveria. Išduoti galima biure esančią kortelę, nebent ji **Užblokuota**: **Neaktyvuotą** kortelę galima atiduoti darbuotojui dar prieš tiekėjui ją aktyvuojant, o kai ji aktyvuota, pakeiskite jos būseną į **Aktyvi**. Galima išduoti ir kortelę, kuri dar neturi telefono numerio: akte jis paliekamas tuščias. Jei po spausdinimo aktas pasikeičia, žymė nuimama: atspausdinkite jį dar kartą ir duokite pasirašyti. Jei po spausdinimo langas uždaromas ar puslapis įkeliamas iš naujo, „Išduoti SIM“ vėl atsidaro su įvestais duomenimis ir atspausdintu aktu. Baldai ir kiti daiktai išduodami be akto, dviem žingsniais.',
          roles: ['admin', 'manager'],
        },
        {
          shots: [
            { name: 'asset', alt: 'SIM puslapis: būsena, turėtojas ir išdavimai' },
            { name: 'give-asset', alt: 'Išduoti SIM: duomenys įvesti, aktas atspausdintas ir pasirašytas, galima išduoti' },
          ],
          roles: ['admin', 'manager'],
        },
        { shots: [{ name: 'asset', alt: 'SIM puslapis: būsena, turėtojas ir išdavimai' }], roles: ['employee'] },
        {
          p: 'SIM ar daikto veiksmai yra juostoje po jo numeriais. Pagrindinis – su žodžiais: **Išduoti SIM** arba **Išduoti turtą**, kai jis biure, **Priimti**, kai kas nors jį turi. Toliau piktogramos: raktas, **Rodyti PIN ir PUK**, ir, kol jis išduotas, spausdintuvas, **Spausdinti aktą**, kuris dar kartą atspausdina jo aktą. Užveskite žymeklį ant piktogramos, kad pamatytumėte jos pavadinimą; jutikliniame ekrane **⋯** jas išvardija ir pavadinimais. Po **⋯** taip pat yra **Redaguoti**, **Paruošti aktyvavimo laišką** ir **Paruošti blokavimo laišką**, o paskutinis – **Pažymėti kaip negrąžintą**.',
          roles: ['admin', 'manager'],
        },
        {
          p: '**Rodyti PIN ir PUK**, raktas tarp SIM veiksmų, parodo jos PIN ir PUK: SIM numerius, kiekvieną kodą dideliais skaitmenimis su mygtuku jam nukopijuoti ir kada tai įrašyta. Jį turi visi, kurie mato SIM korteles, ir slaptažodžio neprašoma. Kiekvienas kartas įrašomas į SIM **Pakeitimai**, bet ne patys kodai. **Baigta** jį uždaro; jis užsidaro ir pats po minutės arba išėjus iš skirtuko. SIM be PIN ir PUK raktas pilkas ir neveikia.',
        },
        { shots: [{ name: 'sim-codes', alt: 'Rodyti PIN ir PUK: SIM PIN ir PUK, kiekvienas su kopijavimo mygtuku' }] },
        { p: 'Išdavimo su aktu kortelės puslapyje rašoma **Pasirašyta kopija įkelta**, su skenuota kopija atsisiųsti, arba **Trūksta pasirašytos kopijos**. Filtras **Dokumentai** randa trūkstamas.' },
        { p: 'Kai darbuotojas pasirašo, nuskenuokite arba nufotografuokite aktą ir po jo išdavimu pasirinkite **Įkelti pasirašytą aktą**: PDF, JPEG arba PNG failą iki 10 MB. Iš nuotraukos pašalinama fotografavimo vieta ir fotoaparato duomenys. Įkėlus dar kartą, ankstesnės kopijos lieka po naujausia.', roles: ['admin', 'manager'], devices: ['tablet', 'desktop'] },
        { p: 'Kai darbuotojas pasirašo, po išdavimu pasirinkite **Įkelti pasirašytą aktą**, tada nufotografuokite aktą arba pasirinkite failą: PDF, JPEG arba PNG iki 10 MB. Iš nuotraukos pašalinama fotografavimo vieta ir fotoaparato duomenys. Įkėlus dar kartą, ankstesnės kopijos lieka po naujausia.', roles: ['admin', 'manager'], devices: ['phone'] },
        { shots: [{ name: 'signed-copy', alt: 'Išdavimas su įkelta pasirašyta kopija' }] },
        { p: 'Pasirašytos kopijos ir kiekvieno akto PDF taip pat laikomi **Dokumentų saugykloje**, susieti su SIM ar įranga ir darbuotoju.', roles: ['admin', 'manager'] },
        {
          p: 'Kai daiktas fiziškai grįžta į biurą, pasirinkite **Priimti**: tada **Registruoti SIM grąžinimą** arba **Registruoti turto grąžinimą** jį ten įrašo. Kiekvienas išdavimas ir grąžinimas lieka jo puslapyje skiltyje **Išdavimai**, o **Spausdinti aktą dar kartą** ir **Atsisiųsti PDF** pateikia jo aktą. Spausdinimas, kiekvienas atsisiųstas PDF ir blokavimo laiškas įrašomi skiltyje **Pakeitimai**. Iš pradžių ji suskleista; pasirinkite **Pakeitimai**, kad ją atidarytumėte.',
          roles: ['admin', 'manager'],
        },
        {
          p: 'Išėjus iš darbo, niekas negrąžinama savaime. Kai darbuotojas negrąžina kortelės, **Pažymėti kaip negrąžintą** įrašo, kur ji yra: vis dar pas jį ar nežinoma. Kortelė lieka jo, kol grįš. Tada **Paruošti blokavimo laišką** pateikia tekstą, kurį nukopijuosite į savo laišką tiekėjui; kai jis patvirtins, ekrane **Keisti būseną** pasirinkite **Užblokuota**.',
          roles: ['admin', 'manager'],
        },
        { p: 'Paieška randa SIM pagal SIM, telefono ar inventoriaus numerį, o daiktą – pagal inventoriaus numerį.' },
      ],
    },
    {
      id: 'sim-scan',
      title: 'Skenuoti SIM',
      roles: ['admin', 'manager'],
      blocks: [
        {
          p: '**Skenuoti SIM** prideda naujai gautas SIM iš jų kortelių: SIM Nr. nuskaitomas iš brūkšninio kodo priekyje, PIN ir PUK – iš nugarėlės. Tai atskira, dar bandoma programa tiems, kurie tvarko įmonės turtą: atidarykite ją iš **Programos**. **SIM kortelės** viršuje grąžina į darbo drabužių programą.',
        },
        {
          p: '**Visoms SIM** rodo, kas kortelėms bendra: tiekėjas, planas ir negrąžinimo vertė iš **Nustatymai**, gavimo data ir pastaba. Pieštukas šalia keičia juos tik šiai siuntai.',
        },
        {
          p: 'Skenuokite **Kamera** kortelę po kortelės: laikykite priekį rėmelyje, tada apverskite kortelę dėl PIN ir PUK; **Be nugarėlės** tęsia be jų. Arba naudokite **Pasirinkti nuotraukas** anksčiau padarytoms nuotraukoms: priekis, tada nugarėlė, kortelė po kortelės. Nuotraukos lieka šiame telefone.',
          devices: ['phone'],
        },
        {
          p: 'Nufotografuokite abi puses: **SIM Nr. nuotrauka**, tada **PIN ir PUK nuotrauka**. Kai SIM Nr., PIN ir PUK užpildyti, SIM patenka į sąrašą ir pradedama kita. Jei skaitmuo nuskaitytas klaidingai, pataisykite jį, tada pasirinkite **Kita SIM**. Taip pat galite skenuoti **Kamera** kortelę po kortelės arba **Pasirinkti nuotraukas**, padarytas anksčiau.',
          devices: ['tablet', 'desktop'],
        },
        {
          p: 'Sąrašas apačioje patikrina visas SIM iš karto ir nurodo, ką taisyti: numeris nėra SIM Nr., nesutampa paskutinis skaitmuo, ta pati SIM du kartus arba ji jau yra **SIM kortelės**. Pašalinkite taisytiną SIM ir nuskenuokite ją dar kartą. **Pridėti 2 SIM** prideda visas iš karto, **Neaktyvuota**, biure; kol bent vieną reikia taisyti, nepridedama nieko. Vienoje siuntoje telpa ne daugiau kaip 100 SIM: likusios praleidžiamos, ir sąrašas tai praneša.',
        },
        { shots: [{ name: 'sim-scan', alt: 'Skenuoti SIM: iš nuotraukų nuskaitytos SIM, patikrintos prieš pridedant' }] },
        {
          p: '**PIN ir PUK** viršuje randa SIM pagal SIM Nr. arba telefono numerį, bent 4 skaitmenis. **Rodyti PIN ir PUK** juos parodo, kaip ir raktas prie SIM ekrane **SIM kortelės**; kiekvienas kartas įrašomas į SIM **Pakeitimai**, bet ne kodai. SIM be jų turi **Pridėti PIN ir PUK**. Jie saugomi užšifruoti ir niekada nerodomi sąraše. Parodyti kodai vėl paslepiami po minutės arba išėjus iš skirtuko. Skenuojamos SIM lieka savo sąraše, kol čia ieškote kurios nors.',
          roles: ['admin', 'manager'],
        },
      ],
    },
    {
      id: 'vault',
      title: 'Dokumentų saugykla',
      roles: ['admin', 'manager'],
      blocks: [
        {
          p: '**Dokumentų saugykloje** laikomi įmonės dokumentai: pažymėjimai, mokymų įrašai, sąskaitos faktūros, turto dokumentai ir kiti, kiekvienas susietas su darbuotojais, įmonėmis, SIM, įranga ar užsakymais, apie kuriuos jis yra. Ji taip pat pati išsaugo **Įmonės turte** įkeltus pasirašytus perdavimo aktus, kiekvieno perdavimo akto PDF ir kiekvieno užsakymo išdavimo įrašo PDF.',
        },
        { p: 'Ją atidarysite per **Daugiau**.', devices: ['phone'] },
        { p: 'Juostoje kairėje atidarykite **Dokumentai**.', devices: ['tablet'] },
        { p: 'Ją atidarysite šoninėje juostoje, po **Įmonės turtas**.', devices: ['desktop'] },
        {
          p: 'Lauke **Ieškoti dokumentų** dokumentą rasite pagal pavadinimą, numerį, susietus vardus, tipą ar žodžius jo faile. Didžiosios raidės ir diakritikai nesvarbūs, užtenka žodžio pradžios: `zuk` randa **Žukauskaitė**. Jei niekas nesutampa, parodomi panašūs rašybos variantai, ir sąraše tai pasakyta. **Tipas** palieka vienos rūšies dokumentus. Pasirinktas dokumentas atsidaro šalia sąrašo, o siauresniame ekrane – vietoj jo.',
        },
        { shots: [{ name: 'vault', alt: 'Dokumentų saugykla: dokumentai su tipu, susiejimais ir galiojimo data, paieška' }] },
        {
          p: '**Įkelti dokumentą…** prideda naują: pasirinkite **Tipas** ir failą – PDF, JPEG ar PNG iki 20 MB, tada įrašykite **Pavadinimas**, datas ir su kuo jis susietas. Iš nuotraukos pašalinama vieta ir fotoaparato duomenys. Kai kurių tipų dokumentai turi būti susieti: pažymėjimas – su darbuotoju, turto dokumentas – su SIM ar įranga.',
        },
        {
          p: 'Dokumente matyti jo tipas, datos, **Kilmė** (**Įkelta**, **Sugeneruota** ar **Išsaugota automatiškai**), **Susieta su** – su kuo jis susietas – ir **Versijos**, naujausia pirma, kiekviena su atsisiunčiamu failu, kas ją pridėjo ir kada. **Pridėti versiją…** prideda naujesnį failą; ankstesni lieka. **Keisti…** keičia pavadinimą, datas ir susiejimus, o **Pašalinti dokumentą…** jį pašalina, prieš tai paklausęs. Visa tai įrašoma skiltyje **Pakeitimai**.',
        },
        { p: 'Dokumentas su **Galioja iki**, pvz., pažymėjimas, likus 30 dienų rodo **Greitai baigs galioti**, vėliau – **Nebegalioja**.' },
        { shots: [{ name: 'vault-document', alt: 'Pažymėjimas atvertas šalia sąrašo: datos, Greitai baigs galioti, susiejimai ir versija' }] },
        {
          p: 'Po kiekviena versija eilutė nurodo, kaip paieškai nuskaityti jos žodžiai: **Laukia nuskaitymo**, **Nuskaityta**, **Teksto nerasta** ar **Nepavyko nuskaityti**. Naudojamas paties PDF tekstas; skenuotas dokumentas ar nuotrauka atpažįstami OCR būdu lietuvių, rusų ar anglų kalba, fone. **Nuskaityti dar kartą** nuskaito iš naujo.',
        },
        {
          p: '**Dokumentai** darbuotojo puslapyje ir SIM ar įrangos puslapyje išvardija su jais susietus dokumentus. Ten **Įkelti dokumentą…** naująjį susieja su jais; **Atidaryti Dokumentų saugyklą** atveria visą sąrašą.',
        },
        {
          p: 'Dokumentai, kurių kilmė **Išsaugota automatiškai**, kyla iš pačios programos įrašų, ir čia jų keisti ar pašalinti negalima: kiekviena kopija, įkelta per **Įkelti pasirašytą aktą**, perdavimo akto PDF, išdavus SIM ar įrangą, ir užsakymo išdavimo įrašo PDF, kai užsakymas tampa **Išduota**. Ant išsaugoto akto ar įrašo **Patikrinti** palygina jį su įrašu, iš kurio jis padarytas: **Sutampa** reiškia, kad įrašo maiša tokia pati, kokia buvo darant kopiją, ir kopijos failas nepakeistas.',
        },
        { shots: [{ name: 'vault-verify', alt: 'Automatiškai išsaugota perdavimo forma, patikrinta mygtuku Patikrinti: Sutampa' }] },
        {
          p: 'Ieškant darbuotojo pagal vardą arba paliekant vieną darbuotoją, virš sąrašo rodomi ir jo **Asmens dokumentai** iš asmens bylų: kiekvieno rūšis, išdavusi valstybė ir galiojimas. Jie nelaikomi Dokumentų saugykloje: vardas atveria darbuotojo puslapį ties **Asmens duomenys**.',
        },
        {
          p: 'Kiekvienos rūšies dokumentai saugomi tiek, kiek reikalauja Lietuvos teisė, tada sunaikinami: sąskaitos faktūros ir turto dokumentai – 10 metų nuo jų datos, perdavimo aktai – 10 metų po to, kai SIM ar įranga grąžinta, pažymėjimai ir mokymų įrašai – 3 metus nuo darbo santykių pabaigos, išdavimo įrašas – 1 metus po daiktų naudojimo laiko pabaigos. Tada dokumente rodoma **Saugoma iki**. **Draudimas naikinti…** saugo dokumentą ilgiau, patikrinimui ar ginčui: nurodykite paskutinę dieną ir priežastį. Draudžiamo naikinti dokumento negalima nei sunaikinti, nei pašalinti.',
        },
        {
          p: 'Darbo sutartis, priedus, konfidencialumo sutartis ir kitus darbo dokumentus mato tik tie, kam suteikta rolė **Darbo dokumentai**; administratoriai – tik turėdami ją. Jie pažymėti **Užšifruota**: užšifruoti atskiru raktu, todėl jų pavadinimai rodomi tik jų pačių puslapyje. Atidarant failą prašoma slaptažodžio, jei neseniai neprisijungėte, ir kiekvienas atidarymas įrašomas. Jie saugomi 50 metų nuo darbo santykių pabaigos, kiti darbo dokumentai – 3 metus.',
        },
        {
          p: 'Turint šią rolę, **Generuoti dokumentą…** po **Dokumentai** darbuotojo puslapyje sukuria dokumentą pagal šabloną: pasirinkite šabloną ir darbo santykius, kuriems jis skirtas, užpildykite, ko jis klausia, pvz., atlyginimą, tada **Peržiūra**. **Generuoti** sukuria būtent tai, ką rodė peržiūra: su numeriu, pvz., `EC-2026-0001`, užrakintą PDF, susietą su darbuotoju ir įmone. Jei po peržiūros kas nors pasikeitė, peržiūrėkite dar kartą. Word šablonu parašytas dokumentas ruošiamas keliomis sekundėmis ilgiau, kol padaromas jo PDF.',
        },
      ],
    },
    {
      id: 'administration',
      title: 'Administravimas',
      roles: ['admin'],
      blocks: [
        { p: '**Administravime** tvarkote, kas gali naudotis programėle ir ką gali daryti, prižiūrite, kaip ji veikia, ir tvarkote organizacijos nustatymus. Jis atsidaro **Apžvalgoje**. Kiti jo ekranai: **Naudotojai**, **Rolės ir teisės**, **Audito žurnalas**, **Sauga**, **Sistema**, **Naudojimas**, **Nustatymai**, **Laiškų šablonai**, **Dokumentų šablonai**, **Tiekėjai** ir **Programų tvarkymas**.' },
        { p: 'Atidarykite jį iš **Daugiau**. Jis turi savo apatinę juostą su **Apžvalga**, **Naudotojai**, **Auditas** ir **Sauga**. Jos **Daugiau** yra **Rolės ir teisės**, **Sistema**, **Naudojimas**, **Nustatymai**, **Laiškų šablonai**, **Dokumentų šablonai**, **Tiekėjai** ir **Programų tvarkymas**, toliau **Programos**, **Darbo drabužiai ir įranga** (grįžti atgal), jūsų paskyra ir **Atsijungti**.', devices: ['phone'] },
        { p: 'Atidarykite jį mygtuku **Admin.** juostos apačioje. Jis turi savo juostą; **Drabužiai** jos apačioje grąžina atgal.', devices: ['tablet'] },
        { p: 'Atidarykite jį mygtuku **Administravimas** šoninės juostos apačioje. Jis turi savo šoninę juostą; **Darbo drabužiai ir įranga** jos apačioje grąžina atgal.', devices: ['desktop'] },
        { p: 'Prisijungiate prie abiejų iš karto, o **Atsijungti** bet kuriame atjungia nuo abiejų. **Administravimą** mato visi, kurių rolės leidžia tvarkyti naudotojus, roles, nustatymus ar tiekėjus arba skaityti audito žurnalą, saugą, sistemą, naudojimą ar atsargines kopijas, su tik tais ekranais, kuriuos atveria jų rolės.' },
      ],
    },
    {
      id: 'overview',
      title: 'Apžvalga',
      roles: ['admin'],
      blocks: [
        { p: '**Apžvalga** atsako į klausimą: ar kas nors negerai? **Reikia dėmesio** išvardija, į ką pažiūrėti, svarbiausia pirmiau, su nuoroda, kur tai sutvarkyti. Kai viskas gerai, rodoma **Niekam nereikia jūsų dėmesio.**' },
        { ul: [
          'Atsarginė kopija nepavyko arba kopijos nebedaromos.',
          'Buvo panaudotas nukopijuotas prisijungimas arba daug prisijungimų nepavyko.',
          'Užklausos nepavyksta arba atsirado nauja klaidos rūšis.',
          'Laikas peržiūrėti prieigą. Peržiūrėkite ją kas 90 dienų.',
          'Audito žurnalas nesutampa su savo antspaudais: kažkas jį pakeitė apeidamas programėlę.',
          'Antspaudams nesuteikiamos laiko žymos: laiko žymų tarnyba neatsako jau parą.',
        ] },
        { p: 'Žemiau esantys **Rodikliai** rodo aktyvius naudotojus, kas prisijungę dabar, šiandienos prisijungimus, paskutinių 24 valandų užklausas, duomenų bazę ir paskutinę atsarginę kopiją.' },
        { shots: [{ name: 'overview', alt: 'Apžvalga: kam reikia dėmesio, toliau rodikliai' }] },
      ],
    },
    {
      id: 'users',
      title: 'Naudotojai',
      roles: ['admin'],
      blocks: [
        {
          ul: [
            'Kurkite, redaguokite ar deaktyvuokite paskyras. Kiekvienai paskyrai priskirkite vieną ar kelias roles: naudotojas gali tai, ką leidžia bet kuri jo rolė. Ką leidžia kiekviena rolė, rodo **Rolės ir teisės**.',
            'Pirmiausia rodomos naujausios paskyros; stulpelio antraštė surikiuoja jas kitaip.',
            'Rolės pakeitimas naudotoją pasiekia per kelias minutes, nereikia jungtis iš naujo. Deaktyvuotas naudotojas atjungiamas visuose įrenginiuose.',
            'Slaptažodžiui atkurti naudokite **⋯ → Nustatyti naują slaptažodį…**.',
            'Negalite deaktyvuoti savo paskyros ar atimti iš savęs rolės, kuri leidžia tvarkyti naudotojus ar roles. Rolę **Administratorius** visada turi bent vienas aktyvus naudotojas.',
            'Jei prisijungėte daugiau nei prieš 12 valandų, prieš išsaugant pakeitimą programėlė paprašys patvirtinti slaptažodį (**Patvirtinkite slaptažodį**).',
          ],
        },
        { shots: [{ name: 'users', alt: 'Naudotojų ekranas' }] },
      ],
    },
    {
      id: 'roles',
      title: 'Rolės ir teisės',
      roles: ['admin'],
      blocks: [
        { p: '**Rolės ir teisės** rodo kiekvieną rolę, ką ji leidžia ir kiek naudotojų ją turi. Rolė – tai teisių rinkinys, pavyzdžiui, **Tvarkyti prekių katalogą** ar **Trinti darbuotojus**. Roles naudotojams skiriate skiltyje **Naudotojai**.' },
        {
          ul: [
            '**Administratorius**, **Vadovas** ir **Darbuotojas** yra įtaisytos rolės. **Administratorius** gali viską ir jo pakeisti negalima: **Peržiūrėti** parodo, ką jis leidžia. Ką leidžia **Vadovas** ir **Darbuotojas**, galite keisti, bet ne jų pavadinimus ar aprašymus, o ištrinti jų negalima.',
            'Teisė **Eksportuoti duomenis** leidžia rolės naudotojams eksportuoti sąrašus. Įtaisytos rolės ją turi; jūsų pridėta rolė – tik jei ją pažymite. Nuimkite žymę **Vadovo** ar **Darbuotojo** rolėje, kad jie nebeeksportuotų. **Audito žurnalo** eksportui reikia atskiros teisės.',
            '**Pridėti rolę** sukuria naują: pavadinimas, kam ji skirta, ir jos teisės. Kai kurioms teisėms reikia kitos, kuri pažymima kartu: teisei **Tvarkyti naudotojus** reikia teisės **Matyti naudotojus**.',
            'Pakeitimas rolę turinčius naudotojus pasiekia per kelias minutes.',
            '**⋯ → Ištrinti rolę…** ištrina rolę, kurios neturi nė vienas naudotojas. Pirmiausia atimkite ją iš naudotojų skiltyje **Naudotojai**.',
            'Jei prisijungėte daugiau nei prieš 12 valandų, prieš išsaugant pakeitimą programėlė paprašys patvirtinti slaptažodį (**Patvirtinkite slaptažodį**).',
          ],
        },
        {
          shots: [
            { name: 'roles', alt: 'Rolės ir teisės: įtaisytos rolės ir jas turintys naudotojai' },
            { name: 'role', alt: 'Rolės teisės, sugrupuotos, prie kiekvienos – ką ji leidžia' },
          ],
        },
      ],
    },
    {
      id: 'audit',
      title: 'Audito žurnalas',
      roles: ['admin'],
      blocks: [
        { p: '**Audito žurnalas** rodo kiekvieną užfiksuotą pakeitimą: kas pakeista, kas pakeitė, kada ir kur. Pakeitimas daromas programoje **Darbo drabužiai ir įranga**, **Administravime**, per darbuotojo **Patvirtinimo nuorodą** arba pačios **Sistemos**.' },
        { p: 'Filtruokite pagal **Sritis**, **Pakeitimas**, **Naudotojas** ir datas. Spustelėkite pakeitimą, kad jis atsivertų šalia sąrašo. Jame matyti kiekvienas laukas prieš ir po, o **Atidaryti programoje „Darbo drabužiai ir įranga“** atidaro įrašą. **Visi šio įrašo pakeitimai** susiaurina sąrašą iki jo.', devices: ['desktop'] },
        { p: 'Filtruokite pagal **Sritis**, **Pakeitimas**, **Naudotojas** ir datas. Bakstelėkite pakeitimą, kad jį atidarytumėte. Jame matyti kiekvienas laukas prieš ir po, o **Atidaryti programoje „Darbo drabužiai ir įranga“** atidaro įrašą. **Visi šio įrašo pakeitimai** susiaurina sąrašą iki jo.', devices: ['tablet'] },
        { p: '**Filtrai** yra srities, pakeitimo, naudotojo ir datų filtrai. Bakstelėkite pakeitimą, kad jį atidarytumėte. Jame matyti kiekvienas laukas prieš ir po, o **Atidaryti programoje „Darbo drabužiai ir įranga“** atidaro įrašą. **Visi šio įrašo pakeitimai** susiaurina sąrašą iki jo.', devices: ['phone'] },
        { ul: [
          '**Antspaudai**, viršuje: kiekvienos dienos pakeitimai užantspauduojami praėjus valandai po dienos pabaigos maiša, kuri apima ir ankstesnę dieną, todėl vėliau pakeistas, pridėtas ar pašalintas pakeitimas išryškėja. **Patikrinti** iš naujo patikrina visus antspaudus; programėlė juos tikrina ir kas valandą.',
          'Kiekvienam antspaudui suteikiama ir laiko žyma: viešoji laiko žymų tarnyba pasirašo antspaudą kartu su laiku. Vėliau iš naujo sudarytas antspaudas negali gauti pradinio laiko, todėl net turintis prieigą prie serverio negali nepastebimai perrašyti žurnalo. Skydelis rodo, iki kurios dienos antspaudams suteiktos laiko žymos.',
          'Jei užantspauduota diena nesutampa arba jos laiko žyma netinkama, pavėluota ar jos nėra, tai parodo Apžvalga. Praneškite serverį prižiūrinčiam asmeniui ir išsaugokite atsargines kopijas iš laiko prieš tą dieną.',
          '**Eksportuoti** (telefone – po **⋯**) atsisiunčia filtrų atrinktus pakeitimus tarp dviejų dienų, ne ilgiau kaip per metus, kaip **CSV, skaičiuoklei** arba **JSON eilutės, archyvui**. Pats eksportas taip pat užfiksuojamas audito žurnale.',
          'Pakeitimai laikomi metų metus (10 metų, jei serveryje nenustatyta kitaip), paskui ištrinami po dieną.',
        ] },
        { shots: [{ name: 'audit-log', alt: 'Audito žurnalas: atidarytas kainos pakeitimas su laukais prieš ir po' }] },
      ],
    },
    {
      id: 'security',
      title: 'Sauga',
      roles: ['admin'],
      blocks: [
        { p: '**Sauga** turi tris skirtukus:' },
        { ul: [
          '**Prisijungimai**: kiekvienas prisijungimas, nepavykęs bandymas, patvirtintas slaptažodis ir atsijungimas su paskyra, adresu, iš kurio jungtasi, ir įrenginiu. Filtruokite pagal įvykį, naudotoją ir datas. Prie nepavykusio bandymo nurodyta priežastis, pvz., **Neteisingas slaptažodis**. Prisijungimų įrašai laikomi 180 dienų.',
          '**Prisijungę įrenginiai**: kiekviena naršyklė, kurioje kas nors šiuo metu prisijungęs. Mygtuku **Atjungti** atjunkite pamestą ar neatpažintą įrenginį: tas asmuo ten turės vėl prisijungti savo slaptažodžiu.',
          '**Prieigos peržiūra**: kiekvienas naudotojas su rolėmis, tuo, ką jos leidžia, ir paskutiniu prisijungimu. Administratoriai ir paskyros, nenaudotos 90 dienų, pažymėti. Patikrinkite, ar kiekvienam vis dar reikia jo prieigos, pakeiskite ją ekrane **Naudotojai**, tada pasirinkite **Pažymėti kaip peržiūrėtą**. Darykite tai kas 90 dienų: Apžvalga primins.',
        ] },
        { p: '**Nukopijuotas prisijungimas sustabdytas** reiškia, kad kažkas panaudojo seną prisijungimo kopiją, todėl jis buvo nutrauktas visuose jį turėjusiuose įrenginiuose. Paklauskite naudotojo, ar tai buvo jis. Jei ne, tegul pasikeičia slaptažodį.' },
        {
          shots: [
            { name: 'security', alt: 'Sauga: prisijungimai su adresu ir įrenginiu' },
            { name: 'access-review', alt: 'Prieigos peržiūra: naudotojai, jų rolės ir paskutinis prisijungimas' },
          ],
        },
      ],
    },
    {
      id: 'system',
      title: 'Sistema',
      roles: ['admin'],
      blocks: [
        { p: '**Sistema** rodo, kaip veikia programėlė. Ji turi tris skirtukus: **Būsena**, **Klaidos** ir **Atsarginės kopijos**.' },
        { ul: [
          '**Būsena**: ar programėlė **Veikia**, jos versija ir kada ji paleista; paskutinių 24 valandų užklausos, kiek jų nepavyko ir kiek jos truko; duomenų bazės dydis ir paskutinė migracija; kiek laikomi prisijungimai, klaidos ir pakeitimai.',
          '**Klaidos**: kas nepavyko serveryje ar kieno nors naršyklėje, kiek kartų ir kada paskutinį kartą. Atidarykite klaidą, kad matytumėte, kas su ja susidūrė, kur ir kokiu įrenginiu. Klaidos laikomos 30 dienų.',
          '**Foninė apdorojimo programa**, skiltyje **Būsena**: programa, kuri fone nuskaito dokumentų tekstą, išsaugo aktus ir įrašus Dokumentų saugykloje ir paverčia Word šablonus PDF. Rodoma, ar ji veikia, kiek darbų laukia ir kurie nepavyko. **Apžvalga** įspėja, kai darbai laukia, o programa neveikia, arba kai darbai nepavyksta.',
          '**Atsarginės kopijos**: žr. toliau.',
        ] },
        { p: 'Kai kas nors nepavyksta, programėlė parodo **Nuoroda į užklausą**, pvz., `9f2c1a7e`. Klaida ekrane **Klaidos** rodo tą pačią nuorodą. Perduokite ją serverį prižiūrinčiam asmeniui: pagal ją jis randa klaidą serverio žurnale.' },
        {
          shots: [
            { name: 'system', alt: 'Sistema: programėlė, jos užklausos ir duomenų bazė' },
            { name: 'errors', alt: 'Klaidos: atidaryta klaida su nuoroda į užklausą' },
          ],
        },
      ],
    },
    {
      id: 'backups',
      title: 'Atsarginės kopijos',
      roles: ['admin'],
      blocks: [
        {
          p: '**Sistema → Atsarginės kopijos** rodo, ar duomenų bazė kopijuojama. Atsarginių kopijų tarnyba serveryje pagal tvarkaraštį kopijuoja visą duomenų bazę, jei nenustatyta kitaip, kiekvieną naktį, ir ištrina senas kopijas pasibaigus laikymo laikui.',
        },
        {
          p: 'Viršutinė eilutė sako, ar viskas gerai. Ji tampa raudona, kai paskutinė kopija nepavyko, kai suplanuota kopija vėluoja arba kai tarnyba nustojo pranešti. Praneškite serverį prižiūrinčiam žmogui.',
        },
        { p: 'Antras įspėjimas rodomas, kol kopijos laikomos tik pačiame serveryje, nes jos dingtų kartu su juo.' },
        {
          ul: [
            '**Paskutinė kopija** ir **Kita kopija**: kada, paskutinės dydis ir kiek ji užtruko.',
            '**Laikoma** ir **Bendras dydis**: dabar laikomos kopijos.',
            '**Naujausios kopijos**: kiekvienas bandymas, naujausi pirmi, nepavykusio – su klaida.',
            '**Nustatymai**: tvarkaraštis, kur kopijos saugomos, kiek laiko laikomos ir ar užšifruotos.',
          ],
        },
        { p: 'Nustatymai keičiami serveryje, ten ir atkuriama kopija: programėlė juos tik rodo.' },
        { shots: [{ name: 'backups', alt: 'Atsarginės kopijos: paskutinė kopija, naujausios kopijos ir nustatymai' }] },
      ],
    },
    {
      id: 'usage',
      title: 'Naudojimas',
      roles: ['admin'],
      blocks: [
        { p: '**Naudojimas** rodo, kaip naudojamasi programėlėmis. Jokie puslapiai nesekami: viskas gaunama iš to, ką programėlė ir taip užfiksuoja.' },
        { ul: [
          'Viršuje: šiandien, per paskutines 7 ir per 30 dienų aktyvūs asmenys iš visų aktyvių paskyrų ir šiandienos prisijungimai.',
          '**Aktyvūs asmenys per dieną** pagal programėlę, su linija kiekvienai rolei. **Prisijungimai per dieną**, su nepavykusiais.',
          '**Patvirtinimo nuorodos per 90 dienų**: kiek nuorodų darbuotojams išsiųsta, atidaryta ir patvirtinta, kiek dar laukia, nebegalioja ar buvo pakeistos.',
          '**Pakeitimai per savaitę** pagal sritį (kuo tamsiau, tuo daugiau) ir daugiausia pakeitimų atlikę asmenys.',
          '**Įrenginiai per 30 dienų** ir **Kalbos**: telefonai, planšetės ir kompiuteriai su jų sistemomis ir naršyklėmis, naudotojų ir darbuotojų kalbos.',
          '**Duomenų kokybė per 90 dienų**: darbuotojai be dydžių ir prekės be kainos ar naudojimo laikotarpio. Kuo mažiau, tuo geriau.',
        ] },
        { shots: [{ name: 'usage', alt: 'Naudojimas: aktyvūs asmenys, prisijungimai ir kita' }] },
      ],
    },
    {
      id: 'settings',
      title: 'Nustatymai',
      roles: ['admin'],
      blocks: [
        {
          p: '**Tiekėjo WhatsApp grupė**: įrašykite grupės pavadinimą ir pakvietimo nuorodą. WhatsApp programėlėje atidarykite grupę, palieskite jos pavadinimą, tada **Pakviesti per nuorodą** ir **Kopijuoti nuorodą**.',
        },
        {
          p: '**Kopijuoti į WhatsApp** tada pasiūlo atidaryti šią grupę, kur įklijuojate užsakymo žinutę. WhatsApp negali atidaryti grupės su jau įrašyta žinute. **Pašalinti grupę** grąžina WhatsApp atidarymą nepasirinkus pokalbio.',
        },
        { shots: [{ name: 'settings', alt: 'Nustatymai: tiekėjo WhatsApp grupė' }] },
        {
          p: '**SIM tiekėjai**: tiekėjai, kuriuos siūlo **Pridėti SIM**. Įrašykite pavadinimą ir pasirinkite **Pridėti**. Vieną pažymėkite kaip **Numatytasis tiekėjas** (jį „Pridėti SIM“ pasirenka iš anksto) arba pasirinkite **Be numatytojo**; kryželis šalia pavadinimo jį pašalina. **Numatytoji negrąžinimo vertė (€)** – suma, kurią „Pridėti SIM“ įrašo naujai kortelei, pavyzdžiui, `25,00`; palikite tuščią, jei jos nėra. Niekas nepasikeičia, kol nepasirenkate **Išsaugoti**.',
        },
        { p: 'Jau užregistruota kortelė savo tiekėjo nekeičia, net jei jį pašalinate iš sąrašo, kaip ir savo negrąžinimo vertės.' },
        { shots: [{ name: 'sim-providers', alt: 'Nustatymai: SIM tiekėjai, vienas iš jų numatytasis, ir numatytoji negrąžinimo vertė' }] },
      ],
    },
    {
      id: 'suppliers',
      title: 'Tiekėjai',
      roles: ['admin'],
      blocks: [
        {
          p: '**Tiekėjai** Administravime – tai įmonės, iš kurių perkamos katalogo prekės: kiekvienos **Vidinis kodas**, pavadinimas, vieta, kiek prekių jai priskirta ir su kuo susisiekti. Ieškokite pagal kodą, pavadinimą, miestą ar kontaktą. Telefone šis ekranas yra **Daugiau**. Pirmiausia rodomi naujausi; stulpelio antraštė surikiuoja juos kitaip.',
        },
        {
          p: '**Pridėti tiekėją** prideda naują. Privalomi jo **Vidinis kodas** (jūsų pačių trumpas kodas) ir **Pavadinimas**; kodas turi skirtis nuo kitų tiekėjų kodų, nepaisant didžiųjų ir mažųjų raidžių. Kitus duomenis įveskite, kiek žinote: **Įmonės kodą** ir **PVM mokėtojo kodą**, **Banko sąskaitą** (IBAN), adresą su dviejų raidžių **Šalimi**, pvz., LT, kontaktinį asmenį, el. paštą, telefoną, svetainę ir pastabas. **Redaguoti** jį pakeičia; pakeitimas matomas visose šio tiekėjo prekėse.',
        },
        {
          p: '**⋯ → Ištrinti tiekėją…** ištrina tiekėją, prieš tai paklausęs, ir nurodo, kiek prekių jam priskirta: jos lieka be tiekėjo. Užsakymai nesikeičia. **⋯ → Pakeitimai** atveria šio tiekėjo **Audito žurnalą**.',
        },
        { p: 'Prekės tiekėjas pasirenkamas prekių kataloge, lange **Redaguoti prekę**. Šį ekraną mato ir tie, kuriems **Rolėse ir teisėse** suteikta teisė **Tvarkyti tiekėjus**.' },
        { shots: [{ name: 'suppliers', alt: 'Tiekėjai: kiekvieno vidinis kodas, vieta, prekės ir kontaktai' }] },
      ],
    },
    {
      id: 'document-templates',
      title: 'Dokumentų šablonai',
      roles: ['admin'],
      blocks: [
        {
          p: '**Dokumentų šablonai** – šablonai, pagal kuriuos generuojamos darbo sutartys ir kiti dokumentai. Kiekvienas skirtas vienam dokumentų tipui ir vienai kalbai, kuri nustato, kaip rašomos datos ir sumos. **Pridėti šabloną** sukuria naują juodraštį. Sąraše jie sugrupuoti pagal tipą, kiekvienoje grupėje naujausi pirmiau, o nebenaudojami – paskutiniai.',
        },
        {
          p: 'Rašykite jį redaktoriuje kaip **Blokai**: antraštės, pastraipos, sąrašai, lentelės, duomenys ir parašų eilutės. Laukai, pvz., `{{employee.name}}`, užpildomi generuojant dokumentą; **Laukai** įterpia lauką ten, kur žymeklis. **Klausiami laukai** – reikšmės, kurias įveda generuojantis, pvz., atlyginimas: **Pridėti klausiamą lauką**. **Peržiūra** parodo šabloną su pavyzdinėmis reikšmėmis.',
        },
        { shots: [{ name: 'document-templates', alt: 'Dokumentų šablonai: darbo sutarties šablonas redaktoriuje su laukais' }] },
        {
          p: 'Arba rašykite jį Word: **⋯ → Įkelti DOCX šabloną…** padaro Word dokumentą juodraščiu, su jo paties išdėstymu, šriftais, lentelėmis, antraštėmis ir poraštėmis. Kiekvieną lauką jame rašykite kaip `{{employee.name}}`; puslapyje išvardyti naudojami laukai ir pasakyta, kurie iš jų nėra laukai. **Pakeisti DOCX…** įkelia pataisytą, **Atsisiųsti DOCX** jį išsaugo, o **Rašyti redaktoriuje** grįžta prie blokų.',
        },
        {
          p: '**Išsaugoti juodraštį** išsaugo pakeitimus. **Paskelbti…** padaro juodraštį niekada nesikeičiančia versija, kurią nuo tada naudoja **Generuoti dokumentą…**. Kiekvienas šablonas turi spausdinti `{{document.number}}`, o Word šablonas – ir `{{document.hash}}`, nes spausdina savo poraštę. **Nebenaudoti…** nustoja jį siūlyti; pagal jį sukurti dokumentai jį ir toliau nurodo.',
        },
      ],
    },
    {
      id: 'manage-apps',
      title: 'Programų tvarkymas',
      roles: ['admin'],
      blocks: [
        {
          p: '**Programų tvarkymas** Administravime – tai programų sąrašo plytelės: kiekviena programa ir nuoroda, sąrašo tvarka. Pasirinkite vieną, kad pamatytumėte, kur ji veikia, kas ją mato, atsiliepimus ir **Pakeitimai**.',
        },
        {
          p: '**Registruoti programą** prideda plytelę: jos pavadinimą kiekviena kalba, trumpąjį vardą (jos vardas adresuose ir įrašuose, nustatomas vieną kartą), ar tai programa, ar nuoroda į vieną programos ekraną, grupę, etapą, paveikslėlį ir spalvą, ir kur ji veikia: **Šioje svetainėje**, su keliu, pvz., /orders/new, ar **Kitoje svetainėje**, su jos https adresu. **Redaguoti** pakeičia vėliau.',
        },
        {
          p: '**Kas mato**: **Visi prisijungę** arba turintys bet kurį pažymėtą leidimą. Plytelės matymas niekam neleidžia daugiau: ką jie gali daryti programoje, vis tiek lemia jų rolės. **Prototipas** ir **Kuriama** rodomi tik bandytojams; **Nebenaudojama** paslepia plytelę nuo visų ir išsaugo jos įrašus.',
        },
        { p: '**Perkelti aukščiau** ir **Perkelti žemiau** keičia jos vietą sąraše. **Atsiliepimai** rodo, ką žmonės atsiuntė iš jos plytelės, naujausius pirmus.' },
        {
          p: '**Versijos ir kanalai** programai, skelbiamai versijomis, pvz., „Skenuoti SIM“, rodo jos versijas, naujausias pirmas, ir kurią atidaro kiekvienas kanalas: **Stabili** – visiems, kurie mato programą, **Beta** ir **Peržiūra** – bandytojams. Kiekvienas diegimas paskelbia naują versiją kanale **Peržiūra**. Kad ją gautų visi, pasirinkite **⋯** šalia jos, tada **Padaryti: Stabili**; norėdami grąžinti ankstesnę, pasirinkite **Padaryti: Stabili** ant senesnės. **Padaryti: Beta** pasiūlo versiją bandytojams, kol ji netapo stabili. Kai peržiūroje yra naujesnė versija nei stabili, tai parašoma.',
        },
        { shots: [{ name: 'manage-apps', alt: 'Programų tvarkymas: „Skenuoti SIM“ šalia sąrašo, su versijomis ir kanalais' }] },
      ],
    },
    {
      id: 'account',
      title: 'Jūsų paskyra',
      blocks: [
        {
          ul: [
            '**Kalba**: English, Lietuvių arba Русский. Pasirinkimas išsaugomas jūsų paskyroje, todėl galioja kiekviename įrenginyje, kuriame prisijungiate. Darbuotojo patvirtinimo puslapis ir įrašas lieka anglų ir rusų kalbomis. Datos rašomos pagal kalbą: 2026-10-15 anglų, 2026.10.15 lietuvių, 15.10.2026 rusų kalba.',
            '**Tema**: **Šviesi**, **Tamsi** arba **Kaip įrenginyje**. Ji išsaugoma šiame įrenginyje ir galioja ir prisijungimo puslapyje.',
            '**Keisti slaptažodį**: kiti jūsų įrenginiai atjungiami, o šis lieka prisijungęs.',
            '**Prisijungę įrenginiai**: visos naršyklės, kuriose esate prisijungę, ir kada jos naudotos paskutinį kartą. **Šis įrenginys** – pirmas. Atjunkite įrenginį, kurio nebenaudojate ar neatpažįstate, arba pasirinkite **Atjungti visus kitus įrenginius**.',
            '**Įdiegti programą**: įtraukia programą į šio įrenginio pradžios ekraną arba paaiškina, kaip tai padaryti. Žr. **Programos įdiegimas**.',
            { text: '**Lentelės eilutės**: **Kompaktiškos** ekrane sutalpina daugiau eilučių.', devices: ['desktop'] },
          ],
        },
        { shots: [{ name: 'account', alt: 'Paskyra: kalba, tema ir slaptažodis' }, { name: 'devices', alt: 'Prisijungę įrenginiai: šis įrenginys ir telefonas' }] },
      ],
    },
    {
      id: 'install',
      title: 'Programos įdiegimas',
      blocks: [
        { p: 'Įtraukite programą į telefono pradžios ekraną ir atidarykite ją kaip bet kurią kitą: savo lange, be naršyklės adreso juostos, pavadinimu **Workwear**.' },
        { p: '**Android**, naršyklėje Chrome:' },
        {
          ol: [
            'Atidarykite **workwear.gavort.nl** naršyklėje **Chrome** ir prisijunkite.',
            'Atidarykite savo paskyrą ir pasirinkite **Įdiegti programą**, tada **Įdiegti**. Jei **Įdiegti programą** nėra, atidarykite Chrome meniu **⋮** ir pasirinkite pridėjimą prie pradžios ekrano.',
            'Palaikykite paspaudę piktogramą **Workwear**: atsiras **Užsakyti**, **Užsakymai**, **Žmonės** ir **Programos**.',
          ],
        },
        { p: '**iPhone arba iPad**, naršyklėje Safari:' },
        {
          ol: [
            'Atidarykite **workwear.gavort.nl** naršyklėje **Safari**.',
            'Bakstelėkite **Bendrinti** (kvadratas su rodykle į viršų), tada **Pridėti prie pradžios ekrano**, tada **Pridėti**.',
            'Atidarykite **Workwear** iš pradžios ekrano ir prisijunkite dar kartą: ten programa turi savo prisijungimą, atskirą nuo Safari. Pažymėkite **Likti prisijungus**, kitaip programa gali prašyti prisijungti kiekvieną kartą, kai ją uždarote.',
          ],
        },
        { p: 'Kompiuteryje ją taip pat galima įdiegti naršyklėmis Chrome ir Edge: paskyroje pasirinkite **Įdiegti programą**. Atidarius iš pradžios ekrano, paskyroje parašyta **Naudojate programą iš pradžios ekrano.**' },
        {
          ul: [
            'Kai paruošta nauja programos versija, apačioje pasirodo pranešimas **Paruošta nauja programos versija.** Užbaikite tai, ką rašote, tada pasirinkite **Įkelti iš naujo**.',
            'Be ryšio programa rodo **Nepavyksta pasiekti serverio**. Ryšiui atsiradus, ji pati vėl atidaro puslapį, arba pasirinkite **Bandyti dar kartą**.',
            'Piktogramos nuorodos yra ta kalba, kurią naudojote pridėdami programą. Pakeitę kalbą, pašalinkite programą iš pradžios ekrano ir pridėkite iš naujo.',
          ],
        },
      ],
    },
    {
      id: 'shortcuts',
      title: 'Paieška ir spartieji klavišai',
      titleOn: { phone: 'Paieška', tablet: 'Paieška' },
      blocks: [
        { p: 'Atidarykite **Daugiau**, tada **Paieška** – rasite įrašų numerius, darbuotojus, prekes, įmonės turtą, dokumentus ir ekranus. Pavyzdžiui, įveskite vardą ir pasirinkite **Naujas užsakymas: …**.', devices: ['phone'] },
        { p: '**Paieška** juostos viršuje randa įrašų numerius, darbuotojus, prekes, įmonės turtą, dokumentus ir ekranus. Pavyzdžiui, įveskite vardą ir pasirinkite **Naujas užsakymas: …**.', devices: ['tablet'] },
        {
          keys: [
            ['`⌘K` / `Ctrl K`', 'Ieško įrašų numerių, darbuotojų, prekių, įmonės turto, dokumentų ir ekranų. Pavyzdžiui, įveskite vardą ir pasirinkite **Naujas užsakymas: …**.'],
            ['`/`', 'Pereina į paieškos arba „Pridėti prekę“ lauką.'],
            ['`G`, tada `D` `O` `H` `E` `A` `C` `S` `U`', 'Pereina į Suvestinę, Kurti užsakymą, Užsakymus, Žmones, Įmonės turtą, Katalogą, Prekių rinkinius arba Naudotojus (Administravime).'],
            ['`J` / `K`, `Esc`', 'Pereina per Užsakymus, SIM korteles, Įrangą ar Prekių katalogą arba uždaro atidarytą įrašą. `Esc` taip pat išeina iš Eksportuoti ir Keisti būseną… nieko nepadarius.'],
            ['`⌘/Ctrl` `Enter`', 'Ekrane „Kurti užsakymą“ atidaro užsakymo peržiūrą.'],
            ['`?`', 'Rodo visus sparčiuosius klavišus.'],
          ],
          devices: ['desktop'],
        },
        { shots: [{ name: 'palette', alt: '⌘K paieška randa darbuotoją' }] },
      ],
    },
  ],
  footer: 'Ekrano nuotraukose rodomi demonstraciniai duomenys. Prekių pavadinimai yra duomenys, todėl rodomi taip, kaip įvesti.',
}
