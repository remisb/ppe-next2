import { plural } from '@ppe/i18n'

import type { RolesText } from '../en/roles'

export const roles: RolesText = {
  title: 'Rolės ir teisės',
  description: 'Ką leidžia kiekviena rolė. Naudotojas gali tai, ką leidžia bet kuri jo rolė; roles naudotojams skirkite skiltyje Naudotojai.',
  onlyRoleManagers: 'Roles keisti gali tik tie, kurie tvarko roles.',
  addRole: 'Pridėti rolę',
  name: 'Pavadinimas',
  descriptionLabel: 'Aprašymas',
  permissions: 'Teisės',
  users: 'Naudotojai',
  actions: 'Veiksmai',
  builtIn: 'Įtaisyta',
  secondFactor: 'Antrasis veiksnys',
  secondFactorHint: 'Jį turintys prisijungia su autentifikavimo programėlės kodu po slaptažodžio.',
  usersCount: (n: number) => plural(n, { one: '# naudotojas', few: '# naudotojai', other: '# naudotojų' }),
  permissionsCount: (n: number) => plural(n, { one: '# teisė', few: '# teisės', other: '# teisių' }),
  editRoleLabel: (name: string) => `Redaguoti: ${name}`,
  viewRoleLabel: (name: string) => `Peržiūrėti: ${name}`,
  editRole: (name: string) => `Redaguoti rolę: ${name}`,
  viewRole: (name: string) => `Rolė: ${name}`,
  editDescription: (users: number) =>
    users === 0
      ? 'Šios rolės kol kas niekas neturi.'
      : plural(users, {
          one: 'Pakeitimas per kelias minutes pasieks # šią rolę turintį naudotoją.',
          few: 'Pakeitimas per kelias minutes pasieks # šią rolę turinčius naudotojus.',
          other: 'Pakeitimas per kelias minutes pasieks # šią rolę turinčių naudotojų.',
        }),
  confirmRemovePermissions: (permissions: number, users: number) =>
    `Atimti ${plural(permissions, { one: '# teisę', few: '# teises', other: '# teisių' })} iš ${plural(users, { one: '# naudotojo', few: '# naudotojų', other: '# naudotojų' })}? Jie nebegalės daryti to, ką ji leidžia, nebent tai leidžia kita jų rolė.`,
  addDescription: 'Paskui skirkite ją naudotojams skiltyje Naudotojai.',
  lockedNote: 'Administratorius gali viską Administravime ir jo pakeisti negalima, kad kas nors visada galėtų tvarkyti naudotojus ir roles.',
  builtInFixed: 'Įtaisytos rolės pavadinimas ir aprašymas nesikeičia.',
  neededBy: (names: string) => `Reikia teisei: ${names}.`,
  enterName: 'Įveskite pavadinimą.',
  nameTooLong: 'Naudokite ne daugiau kaip 100 simbolių.',
  descriptionTooLong: 'Naudokite ne daugiau kaip 500 simbolių.',
  nameTaken: 'Rolė tokiu pavadinimu jau yra.',
  deleteRole: 'Ištrinti rolę…',
  deleteQuestion: (name: string) => `Ištrinti rolę „${name}“? Jos neturi nė vienas naudotojas.`,
  inUse: 'Šią rolę turi naudotojai. Pirmiausia atimkite ją skiltyje Naudotojai.',
  groups: {
    administration: 'Administravimas',
    launcher: 'Programų sąrašas',
    workwear: 'Darbo drabužiai ir įranga',
    personnel: 'Asmens bylos',
    vault: 'Dokumentų saugykla',
    qualifications: 'Kvalifikacijos',
    dashboards: 'Suvestinės',
  },
  permission: {
    'identity.user.read': { label: 'Matyti naudotojus', grants: 'Naudotojų ir jų rolių sąrašas.' },
    'identity.user.write': {
      label: 'Tvarkyti naudotojus',
      grants: 'Pridėti, keisti, išjungti ir trinti naudotojus, keisti jų slaptažodžius ir skirti jiems roles.',
    },
    'access.role.write': { label: 'Tvarkyti roles', grants: 'Pridėti, keisti ir trinti roles bei suteikti bet kokią teisę.' },
    'settings.setting.write': { label: 'Keisti nustatymus', grants: 'Įmonės pavadinimas, tiekėjo WhatsApp grupė ir SIM tiekėjai.' },
    'template.email.write': { label: 'Keisti laiškų šablonus', grants: 'Programos ruošiamų laiškų tekstas, pvz., SIM aktyvavimo ir blokavimo laiškų.' },
    'vault.template.write': { label: 'Tvarkyti dokumentų šablonus', grants: 'Rašyti šablonus, pagal kuriuos generuojamos darbo sutartys ir kiti dokumentai, juos skelbti ir nebenaudoti.' },
    'catalogue.supplier.write': { label: 'Tvarkyti tiekėjus', grants: 'Pridėti, keisti ir ištrinti tiekėjus, iš kurių perkamos katalogo prekės.' },
    'workwear.company.write': { label: 'Tvarkyti įmones', grants: 'Pridėti, keisti ir ištrinti įmones, kuriose dirba darbuotojai, ir pasirinkti numatytąją.' },
    'workwear.backup.read': { label: 'Matyti atsargines kopijas', grants: 'Ar duomenų bazė kopijuojama, ir naujausios kopijos.' },
    'audit.event.read': { label: 'Matyti audito žurnalą', grants: 'Kiekvienas užfiksuotas pakeitimas visuose įrašuose: kas ir kada jį atliko.' },
    'audit.event.export': {
      label: 'Eksportuoti audito žurnalą',
      grants: 'Atsisiųsti pakeitimus pagal filtrus, ne daugiau kaip metus, CSV arba JSON eilutėmis. Kiekvienas eksportas užfiksuojamas.',
    },
    'workwear.security_log.read': {
      label: 'Matyti saugą',
      grants: 'Prisijungimai ir nesėkmingi bandymai su adresais, visų prisijungę įrenginiai ir prieigos peržiūra.',
    },
    'ops.system.read': {
      label: 'Matyti sistemą',
      grants: 'API būsena ir užklausos, duomenų bazė ir klaidų sąrašas su kiekvienos klaidos nuoroda.',
    },
    'workwear.usage.read': {
      label: 'Matyti naudojimą',
      grants: 'Kas ir iš ko naudojasi programomis, prisijungimai ir pakeitimai laike, patvirtinimo nuorodų eiga ir duomenų kokybė.',
    },
    'workwear.ai_usage.read': { label: 'Matyti DI naudojimą', grants: 'Kiekvienas programos kreipimasis į DI modelį (spalvota nuotrauka), jo žetonai ir kaina, kas ir kada.' },
    'launcher.app.admin': { label: 'Tvarkyti programas', grants: 'Programų sąrašo programos ir nuorodos: registruoti, keisti, kas kurią mato, tvarka ir atsiliepimai.' },
    'launcher.app.preview': { label: 'Matyti bandomas programas', grants: 'Prototipai ir kuriamos programos programų sąraše, įjungus „Rodyti bandomas programas“.' },
    'workwear.data.export': { label: 'Eksportuoti duomenis', grants: 'Atsisiųsti bet kurio matomo sąrašo eilutes, rodomas ar pažymėtas, kaip Excel ar CSV. Audito žurnalas turi savo.' },
    'employee.profile.read': {
      label: 'Matyti darbuotojų profilius',
      grants: 'Darbuotojo kodą, pastabas, pageidaujamą kalbą ir nuotraukas, taip pat gimimo datą, pilietybę ir lytį iš asmens dokumento. Vardus mato visi.',
    },
    'employee.profile.write': {
      label: 'Tvarkyti darbuotojų profilius',
      grants: 'Pridėti naują darbuotoją, keisti darbuotojo vardą, kodą, pastabas ir kalbą, pridėti, keisti ir šalinti jo nuotraukas. Reikia leidimo „Matyti darbuotojų profilius“.',
    },
    'employee.size.read': {
      label: 'Matyti darbuotojų dydžius',
      grants: 'Darbuotojo ūgį, drabužių ir avalynės dydį ir kam jų trūksta. Kuriant užsakymą jie naudojami ir be šio leidimo.',
    },
    'employee.size.write': {
      label: 'Tvarkyti darbuotojų dydžius',
      grants: '„Keisti dydžius“, dydžiai pridedant ir keičiant darbuotoją, „Išsaugoti kaip numatytąjį“ kuriant užsakymą. Reikia leidimo „Matyti darbuotojų dydžius“.',
    },
    'employee.employee.delete': { label: 'Trinti darbuotojus', grants: 'Jų užsakymai ir įrašai lieka.' },
    'employee.employee.merge': {
      label: 'Sujungti darbuotojus',
      grants: 'Du to paties žmogaus įrašus padaryti vienu: jo užsakymai, įmonės turtas ir nuotraukos pereina į paliktą įrašą. Reikia teisių Tvarkyti darbuotojų profilius ir Tvarkyti darbuotojų dydžius.',
    },
    'catalogue.item.write': {
      label: 'Tvarkyti prekių katalogą',
      grants: 'Pridėti ir keisti prekes ir jų naudojimo laikotarpius; išjungti ir trinti jas. Kainoms reikia leidimo „Keisti prekių kainas“.',
    },
    'catalogue.item_price.write': { label: 'Keisti prekių kainas', grants: 'Nustatyti ir keisti prekės kainą ir pirkimo kainą.' },
    'catalogue.item_set.read': {
      label: 'Matyti prekių rinkinius',
      grants: 'Prekių rinkinių ekranas ir kurie rinkiniai turi prekę. Kuriant užsakymą aktyvūs rinkiniai siūlomi visiems.',
    },
    'catalogue.item_set.write': { label: 'Tvarkyti prekių rinkinius', grants: 'Pridėti, keisti ir trinti prekių rinkinius.' },
    'order.order.delete': { label: 'Trinti užsakymus', grants: 'Pašalinti demonstracinius ir bandomuosius užsakymus; įrašas ir jo istorija lieka.' },
    'asset.equipment.write': {
      label: 'Tvarkyti įrangą ir baldus',
      grants: 'Pridėti įrangą ir baldus, išduoti juos darbuotojams ir registruoti grąžinimą. Dar reikia leidimo „Matyti įrangą ir baldus“.',
    },
    'asset.sim.read': {
      label: 'Matyti SIM korteles',
      grants: 'SIM kortelių ekraną, kiekvieną SIM ir pas ką ji yra: darbuotojų puslapiuose, paieškoje ir suvestinėse. Taip pat Rodyti PIN ir PUK, kiekvienas kartas užfiksuojamas. Be šio leidimo SIM nematomos.',
    },
    'asset.sim.write': {
      label: 'Tvarkyti SIM',
      grants: 'Pridėti ir skenuoti SIM, jas keisti, keisti jų būseną, išduoti darbuotojams, registruoti grąžinimą ir paruošti jų laiškus. Reikia leidimo „Matyti SIM korteles“.',
    },
    'asset.equipment.read': {
      label: 'Matyti įrangą ir baldus',
      grants: 'Kiekvieną daiktą ir pas ką jis yra: įmonės turte, darbuotojų puslapiuose ir paieškoje. Be šio leidimo jų nemato net administratorius.',
    },
    'personnel.document.read': {
      label: 'Matyti asmens dokumentus',
      grants: 'Asmens dokumentus jo puslapyje ir „Rodyti dokumentą“: numerį, asmens kodą ir kopijas, patvirtinus slaptažodį. Kiekvienas parodymas įrašomas.',
    },
    'personnel.document.write': {
      label: 'Importuoti asmens dokumentus',
      grants: 'Nuskaityti ir išsaugoti pasus ir asmens tapatybės korteles „Dokumentų importe“, pridėti ar atnaujinti darbuotoją, pažymėti darbo pabaigą ir draudimą naikinti.',
    },
    'personnel.portrait.colorize': {
      label: 'Kurti DI spalvotas nuotraukas',
      grants: 'Nuspalvinti dokumento portretą DI (OpenAI), asmeniui sutikus. Kiekvienas naudojimas skaičiuojamas „DI naudojime“.',
    },
    'vault.document.read': {
      label: 'Matyti dokumentus',
      grants: 'Dokumentų saugykla ir dokumentai darbuotojų bei turto puslapiuose: atidaryti ir atsisiųsti. Darbo dokumentams reikia atskiros rolės.',
    },
    'vault.document.write': {
      label: 'Tvarkyti dokumentus',
      grants: 'Įkelti dokumentus ir naujesnes versijas, keisti jų duomenis ir susiejimus, juos pašalinti. Reikia teisės „Matyti dokumentus“.',
    },
    'vault.employment.read': {
      label: 'Matyti darbo dokumentus',
      grants: 'Darbo sutartys, jų priedai, konfidencialumo sutartys ir kiti darbo dokumentai Dokumentų saugykloje ir darbuotojų puslapiuose: atidaryti patvirtinus slaptažodį. Kiekvienas atidarymas įrašomas.',
    },
    'vault.employment.write': {
      label: 'Tvarkyti darbo dokumentus',
      grants: 'Įkelti darbo dokumentus ir naujesnes versijas, juos keisti ir šalinti, nustatyti draudimą naikinti. Reikia teisės „Matyti darbo dokumentus“.',
    },
    'competence.qualification.read': {
      label: 'Matyti kvalifikacijas',
      grants: 'Asmens pozicijos, lygiai, suvirinimo gebėjimai ir kiti įgūdžiai bei kvalifikacijų filtrai sąraše „Darbuotojai“.',
    },
    'competence.qualification.write': {
      label: 'Tvarkyti kvalifikacijas',
      grants: 'Keisti asmens kvalifikacijas. Reikia teisės „Matyti kvalifikacijas“.',
    },
    'competence.topology.read': {
      label: 'Matyti kvalifikacijų topologiją',
      grants: 'Grupės ir žymos, iš kurių renkamos kvalifikacijos, ir jų versijos.',
    },
    'competence.topology.write': {
      label: 'Tvarkyti kvalifikacijų topologiją',
      grants: 'Keisti kvalifikacijų topologijos juodraštį ir jį skelbti. Reikia teisės „Matyti kvalifikacijų topologiją“.',
    },
    'dashboard.overview.read': { label: 'Suvestinė', grants: 'Išlaidos, laukiantys užsakymai ir trūkumai.' },
    'dashboard.manager.read': { label: 'Vadovo suvestinė', grants: 'Prekės, kainos ir pirkimai.' },
    'dashboard.employee.read': { label: 'Darbuotojo suvestinė', grants: 'Paties naudotojo užsakymai ir ką užsakyti toliau.' },
  },
}
