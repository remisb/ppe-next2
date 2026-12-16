import type { Guide } from './guide'

const who = { admin: 'Administrators', manager: 'Managers', employee: 'The employee role' } as const

export const en: Guide = {
  title: 'User guide',
  lede: "The app records workwear and safety equipment given to employees. You prepare an order and mark it as ordered. After the employee receives the items, they confirm receipt, and the app keeps a locked record in English and Russian. It also keeps track of the company's SIMs, equipment and furniture, and who holds each one.",
  language: 'Guide language',
  device: 'Device',
  devices: { phone: 'Phone', tablet: 'Tablet', desktop: 'Desktop' },
  contents: 'Contents',
  key: 'Key',
  does: 'Does',
  onlyFor: (roles) => `${roles.map((r, i) => (i === 0 ? who[r] : who[r].toLowerCase())).join(' and ')} only`,
  sections: [
    {
      id: 'sign-in',
      title: 'Sign in',
      blocks: [
        {
          ol: [
            'Open **workwear.gavort.nl** and sign in with your email and password.',
            {
              text: 'Your first screen depends on your role:',
              items: [
                { text: 'Administrators start on **Apps**, every app their roles open; Workwear & Equipment opens on the **Dashboard**.', roles: ['admin'] },
                { text: 'Managers start on **Apps**; Workwear & Equipment opens on the **Manager Dashboard**.', roles: ['manager'] },
                { text: 'The employee role starts on the **Employee Dashboard**.', roles: ['employee'] },
              ],
            },
          ],
        },
        { p: 'The bar at the bottom holds **Home**, **Orders**, **New order** and **People**. **More** holds the rest: the other sections, **Search**, **Help**, your account and **Sign out**.', devices: ['phone'] },
        { p: 'The rail on the left holds every section, with **Search** at the top. **Help**, your account and **Sign out** are at its foot.', devices: ['tablet'] },
        { p: 'The sidebar holds every section and **Search…** (`⌘K`). **Orders**, **Item Catalogue** and **Item Sets** are listed under **Workwear**. Choose **Workwear** to hide or show them; while they are hidden, it shows the number of orders waiting for confirmation. **Help**, **Keyboard shortcuts**, your account and **Sign out** are at its foot.', devices: ['desktop'] },
        { p: "On every screen, the bar at the top with the screen's name and its buttons stays in view as you scroll. **⋯** in it holds the screen's less common actions and, on a phone, the buttons that do not fit." },
        { p: 'With **Keep me signed in** ticked, you stay signed in on this device after closing the app or restarting the device, for up to 30 days, or until you have not used it for 14 days. On a shared computer, untick it: you are signed out when the browser closes, and after 12 hours at the latest.' },
        { p: '**Sign out** ends your sign-in on this device. When you change your password, your other devices are signed out. When an administrator resets your password or deactivates your account, you are signed out everywhere.' },
        {
          shots: [
            { name: 'sign-in', alt: 'The sign-in screen with email, password and Keep me signed in', phone: true },
            { name: 'sign-in-dark', alt: 'The same screen with the Dark theme', phone: true },
          ],
        },
      ],
    },
    {
      id: 'launcher',
      title: 'App Launcher',
      roles: ['admin', 'manager'],
      blocks: [
        {
          p: '**Apps** shows every app your roles open as big tiles, in groups: **Workwear & PPE**, **Company Assets**, **People & Crew** and **Administration**. Some tiles open one screen of an app, such as **Create Order** or **SIM Cards**. With more than one app, you start here when you sign in.',
        },
        { p: 'To come back to it, choose **Apps** in **More**, in Workwear & Equipment and in Administration alike.', devices: ['phone'] },
        { p: 'To come back to it, choose **Apps** at the foot of the rail, in Workwear & Equipment and in Administration alike.', devices: ['tablet'] },
        { p: 'To come back to it, choose **Apps** at the foot of the sidebar, in Workwear & Equipment and in Administration alike, or find **App Launcher** with `⌘K`.', devices: ['desktop'] },
        { p: 'In Scan SIMs it is the grid icon at the top.' },
        {
          p: 'Type in **Search apps and screens** to narrow the tiles by name or group; `Enter` opens the first. A tile opens its app here. A tile with ↗ is another site with its own sign-in, such as **PPE Crew**, and opens in a new tab. A badge on a tile gives its stage, such as **Pilot**.',
        },
        { p: 'The groups on the left show one group at a time, or your **Pinned** tiles. `⌘K` or `/` puts the cursor in the search.', devices: ['desktop'] },
        {
          p: '**⋯** on a tile says where it runs and its address, with **Open** and **Pin**. Pinned tiles come first, under **Pinned**, on every device you sign in on; **Unpin** takes one away. Under **Recent** are the apps you opened last on this device.',
        },
        {
          p: "An app's **⋯** also has **Feedback**: tell its team how it worked for you, **Works well**, **Confusing** or **Something broke**, and what you were trying to do. Administrators read it on **Manage apps**.",
        },
        { shots: [{ name: 'launcher', alt: 'App Launcher: the apps and shortcuts in groups, with the search' }] },
        {
          p: 'Apps still being tried, **POC** and **In development**, show only to people with the **Testers** role, once they turn on **Show apps in testing**.',
        },
        {
          p: "Some apps, such as Scan SIMs, come in versions. **Stable** is the one everyone uses; testers may also be offered **Beta** and **Preview** while a new version is tried. When an app has more than Stable for you, its **⋯** has **Versions**: choose one, and the app opens on it for you from then on, even from a bookmark or another app's link, its tile saying which. Inside the app, a stripe at the top says **You are using Beta** and the version; switch versions there, or choose **Back to Stable**.",
        },
        {
          p: 'If your pins or your choice of version cannot be saved, App Launcher puts them back as they were and says so: **Your pins could not be saved.** Try again in a moment.',
        },
      ],
    },
    {
      id: 'dashboard',
      title: 'Dashboard',
      blocks: [
        { p: "The figures at the top show the orders awaiting confirmation, this month's spending and the replacements due.", roles: ['admin'] },
        { p: '**Needs you** lists what to do next, most urgent first. Each line has a button for its task:', roles: ['admin'] },
        {
          ul: ['An overdue item: **Reorder**.', 'An unconfirmed order: **Send link**.', 'A missing size: **Add sizes**.', 'An item without a price: **Fix**.'],
          roles: ['admin'],
        },
        { p: 'The **Backups** card says whether the database is backed up. Choose it to open **Backups** in **Administration**.', roles: ['admin'] },
        { shots: [{ name: 'dashboard', alt: 'The Dashboard: figures and the Needs you list' }], roles: ['admin'] },
        {
          p: 'The **Manager Dashboard** covers items, prices and purchasing: what is on order, spending by item, the replacements that will need buying, recent price changes, what holds up ordering in the catalogue and item sets, and the sizes to stock.',
          roles: ['manager'],
        },
        {
          p: "The **Employee Dashboard** starts with what needs doing: your orders still waiting for the employee's confirmation (**Send link**), items due for replacement and employees missing a size. Below are your orders by month and those given recently.",
          roles: ['employee'],
        },
        { p: 'If you hold more than one role, **Dashboards** at the top switches between your dashboards.' },
      ],
    },
    {
      id: 'create',
      title: 'Create an order',
      blocks: [
        {
          ol: [
            { text: 'Tap **New order** in the bar at the bottom.', devices: ['phone'] },
            { text: 'On **Orders**, choose **Create Order** at the top.', devices: ['tablet', 'desktop'] },
            "In **Assigned to**, type part of the employee's name. For someone new, choose **+ Add New Employee**.",
            { text: 'Add the items:', items: ['**Item Set** adds a whole kit in one tap.', { text: '**Add Item** adds one item.', devices: ['phone', 'tablet'] }, { text: '**Add Item** adds one item. Press `/` to jump to it.', devices: ['desktop'] }] },
            {
              text: "Check each line's size and quantity:",
              items: ["Sizes come from the employee's saved sizes. Clothing is picked by letter, for example `S (44–46)`.", "You can't order until every missing size is chosen.", "If you choose a size other than the employee's saved one, you're asked **Different size selected. Save it to employee profile?** **Save** keeps it for their future orders; **Skip size update** uses it on this order only."],
            },
            { text: 'Tap **Review** in the bar at the bottom of the screen. It also shows the number of lines and the total.', devices: ['phone', 'tablet'] },
            { text: 'Choose **Review and mark as ordered** in the panel on the right, or press `⌘/Ctrl` `Enter`.', devices: ['desktop'] },
          ],
        },
        { p: 'This device keeps a draft of the order while you work; **⋯ → Clear order…** at the top empties it, after asking. **Copy for WhatsApp**, for the supplier\'s message, is in the review.' },
        { shots: [{ name: 'create-order', alt: 'Create Order with an employee, a kit applied and sizes chosen' }] },
      ],
    },
    {
      id: 'review',
      title: 'Review and Mark as Ordered',
      blocks: [
        {
          ol: [
            'Check the lines and the total.',
            'Choose **Mark as Ordered**. The order is now **Ordered**, and you can no longer edit it. The app also creates the employee\'s confirmation link.',
            'Send the employee the link with **Share link via WhatsApp** or **Copy link**. The link is valid for 7 days, and the app shows it only once.',
          ],
        },
        { p: 'If the employee will sign on paper, choose **Print Record** instead.' },
        { p: "**Copy for WhatsApp**, in the review, copies the message for the supplier. When an administrator has set the supplier's WhatsApp group in **Administration**, on **Settings**, it then offers to open that group: paste the message there." },
        {
          shots: [
            { name: 'review', alt: 'The Review order dialog' },
            { name: 'ordered', alt: 'The ordered order with its confirmation link' },
          ],
        },
      ],
    },
    {
      id: 'confirm',
      title: 'The employee confirms',
      blocks: [
        {
          ol: [
            "The employee opens the link. They don't need an account.",
            'They check the items, their prices and the total, in English or Russian (**EN / RU**). The page opens in their preferred language when it is English or Russian.',
            'They tick the statement and tap **Confirm receipt**. The order becomes **Given**.',
          ],
        },
        { shots: [{ name: 'confirm-phone', alt: 'The confirmation page on a phone', phone: true }] },
      ],
    },
    {
      id: 'orders',
      title: 'Orders',
      blocks: [
        { p: '**Orders** lists every order placed. **Create Order**, at the top, starts a new one; on a phone, **New order** in the bar at the bottom does.' },
        {
          p: '**All**, **Ordered** and **Given** filter the orders by status; point at one to see what it counts. You can also filter by employee and date. Click a record number to open the order beside the list. `J` and `K` move between orders, and `Esc` closes the order.',
          devices: ['desktop'],
        },
        { p: '**All**, **Ordered** and **Given** filter the orders by status. You can also filter by employee and date. Tap an order to open it; the arrow **←** at its top takes you back to the list.', devices: ['tablet'] },
        { p: '**All**, **Ordered** and **Given** filter the orders by status. The employee search is always above the list; **Filters** holds **Date**. The sort button above the orders says their order in words, such as **Date, newest first**: choose it to sort by another column or to reverse the order. Tap an order to open it; the arrow **←** at its top takes you back to the list. Its number and its actions stay at the top as you scroll.', devices: ['phone'] },
        {
          p: '**Date** shows **All dates** at first; choose **Last 7 days**, **This month** or **Previous month** instead. **Custom range…** opens **From** and **To** in its place: **Apply** makes that range the choice shown, such as **2026-09-01 – 2026-09-30**, and **Cancel** leaves the filter as it was. Choose **Custom range…** again to change it.',
        },
        {
          p: 'Every date field, here and elsewhere, takes a date as your language writes it: **2026-10-15**. Type the digits and the separators are added for you. In an empty field the current year comes first as you start typing; to use another year, type it over. Or choose the calendar beside the field and pick a day: days you cannot choose, such as a **To** before **From**, are greyed out. A date that does not exist is refused, and **Apply** waits until it is put right.',
        },
        { shots: [{ name: 'date-picker', alt: 'Custom range open over the Date filter, with the From calendar' }] },
        { p: "An order's actions are in the bar under its number: the main one with its words, then icons, then **⋯**. Point at an icon to see its name; on a touch screen, **⋯** lists them by name too. An **Ordered** order has these:" },
        {
          ul: [
            '**Create confirmation link** (**Create link** where there is little room) makes a new link for the employee and shows it below, with **Copy link** and **Share link via WhatsApp**. The button then becomes **Confirmation link**, which hides and shows that link. Once you leave the order the link is no longer shown; a new one replaces it.',
            'The printer, **Print Order**, prints the order\'s record for the employee to sign.',
            'The signature, **Mark as Signed & Given**, records that the employee signed the printed record. The app asks first; the order is then **Given**, with a green **Signed** badge beside its status.',
            '**⋯ → Copy for WhatsApp** copies the order\'s message for the supplier again, on a **Given** order too.',
          ],
        },
        { p: '**⋯ → Delete order…** removes an order, such as a test order, after asking.', roles: ['manager'] },
        { p: "An order's **Changes** list what happened to it and who did it: ordered, a link made or opened, given. They are closed at first; choose **Changes** to open them." },
        { shots: [{ name: 'history', alt: 'Orders with an ordered order open' }] },
      ],
    },
    {
      id: 'record',
      title: 'Items Given Record',
      blocks: [
        { p: 'A **Given** order has a locked record in English and Russian. Open it with **View Order**.' },
        {
          ul: [
            '**Print Record** prints it on one A4 page; the printer, **Print Order**, on the order does the same.',
            '**Download PDF** saves it as a PDF file.',
            '**Share via WhatsApp** sends it.',
          ],
        },
        { p: 'Dates on the record, and on the printed and PDF assignment forms of Company Assets, are written **2026 10 15**, the same in every language.' },
        { shots: [{ name: 'record', alt: 'The bilingual Items Given Record' }] },
      ],
    },
    {
      id: 'employees',
      title: 'People',
      blocks: [
        { p: 'The list shows everyone the app keeps, each with their sizes and note, and marks anyone missing a size. A long note is cut to one line; open the employee to read it all. The tabs above the list choose who is shown: **All**, **Employed**, **Candidates**, **Former**, **Migris**, and **Missing a size** when someone is missing one. The people added most recently come first. To sort by another column, choose its heading, or the sort button above the list where headings are hidden; choosing the same heading a third time goes back to **Newest first**.', devices: ['phone', 'tablet'] },
        { p: "The list shows everyone the app keeps, each with their company, code and note, and marks anyone missing a size beside the name; their sizes are on their record. A long note is cut to one line; point at it to read it all, or open the employee. The tabs above the list choose who is shown: **All**, **Employed**, **Candidates**, **Former**, **Migris**, and **Missing a size** when someone is missing one; point at a tab to see what it lists. The people added most recently come first. To sort by another column, choose its heading, or the sort button above the list where headings are hidden; choosing the same heading a third time goes back to **Newest first**.", devices: ['desktop'] },
        {
          p: "From the **People** list, an employee opens beside it: `J` and `K` move to the next or previous one, and `Esc` closes it. From anywhere else, such as an order, a SIM or an item they hold, **Replacements due**, a dashboard or **Search**, the **employee's page** opens instead: the same record the width of the screen, with what they were given and hold on the left and their sizes, photos and documents on the right. The link above its name, such as **← WE-000010**, takes you back where you came from. Beside the list, **Open page** opens their page too, and so does a name in the list opened in a new tab.",
          devices: ['desktop'],
        },
        {
          p: "From the **People** list, an employee opens in place of the list, and the arrow **←** at the top takes you back to it. From anywhere else, such as an order, a SIM or an item they hold, **Replacements due**, a dashboard or **Search**, the **employee's page** opens, and its **←** takes you back where you came from.",
          devices: ['phone', 'tablet'],
        },
        { p: 'Each employee shows:' },
        { ul: ['**Sizes** and **Preferred language**, each with its own **Edit**;', '**Items given**: every item given, with its usage time and replacement date;', '**Ordered, not yet given**: orders not yet given;', 'the company assets they hold, and held before: **Given SIM** and **Equipment**;', '**Changes**: who changed their details or sizes, and when.'] },
        { p: 'The sections below the sizes are closed at first, each title counting what it holds; choose a title to open or close it.' },
        { p: "**Edit** beside **Sizes** turns them into their fields right there: **Save** keeps them for future orders, **Cancel** leaves them as they were. A red **Missing** opens that size's field. The preferred language is changed the same way." },
        {
          p: "A **Migris** tag beside a name shows where the person's documents stand in Migris, Lithuania's migration information system. A candidate not yet submitted has a grey **Migris**. While waiting for the answer, it shows the weeks since the submission in half weeks, such as **Migris 2.5 wk**: green under 4 weeks, yellow at 4 to 4.5, red from 5. Once the answer is in, the tag goes, until the permit is within 60 days of its end: then it says **Migris: ends** and the day, and **Migris: ended** once past. Point at the tag, or tap it, to see the submission day, the waiting time, the **Indicative decision** (the submission plus 28 days) or, once that has passed, how **Late** it is, the answer, the **Valid until** day and the notes. The **People** list shows the same tag after the name.",
        },
        {
          p: "Under **Actions**, **Submit for Migris…** records the day the documents were submitted, for anyone: a candidate, or an employee whose permit is ending and who applies for an extension. The status becomes **Waiting**. **Update Migris…** then records Migris's answer: the status, the day it came (choosing an answer fills in today) and notes, and with **Approved** the permit's **Valid until** day. Submitting again starts over: the status is **Waiting** again and the answer and notes are cleared, but the permit's **Valid until** day stays until a new approval. A permit ending within 60 days is also listed under **Needs attention**, with **Submit for Migris…**.",
        },
        {
          p: "The **People** list opens on **All**, everyone: employees, candidates and former employees, each candidate and former employee marked so. **Employed** lists those employed now. **Migris**, after **Former**, lists those waiting for Migris's answer and those whose permit is ending or has ended, the most urgent first. A person leaves it once **Update Migris…** records **Approved** or **Rejected** and the day Migris answered, with a permit valid for more than 60 days.",
        },
        { p: 'At the top, **New order** starts an order for them. The pencil, **Edit details**, changes their name, code and notes; **⋯** holds **Merge with…** and **Delete employee…**.', roles: ['admin', 'manager'] },
        { p: '**New order**, at the top, starts an order for them.', roles: ['employee'] },
        { p: 'An employee who still holds a company asset cannot be deleted: leaving never returns it. Register its return first.', roles: ['admin', 'manager'] },
        {
          p: "Before adding someone, the app checks whether they may already be here: the same name with the words in another order, without accents or in another alphabet, or a name a letter or two apart. **Add New Employee** then shows **This person may already be an employee**. **Use This Employee** opens that employee, or chooses them for the order in **Create Order**. If it is someone else, **Add as New Employee** adds them anyway.",
        },
        { shots: [{ name: 'duplicate-warning', alt: 'Add New Employee warning that the person may already be an employee' }] },
        {
          p: "When one person has two records, **People** shows above the list which two employees may be the same person. **Review** opens **Merge Employees** for them; **Not the Same Person** stops the app asking about those two. You can also choose **Merge with…** under **⋯** on an employee's page.",
          roles: ['admin', 'manager'],
        },
        {
          ol: [
            'In **Keep record**, choose the record to keep. The other one is removed.',
            'In each row, choose the value to keep: the name, code, height, sizes and preferred language. Both notes are kept.',
            'Check what moves to the record kept: its orders, company assets and photos. Receipts and signed forms keep the name they were signed with.',
            'Choose **Merge Employees**. The app asks first: a merge cannot be undone.',
          ],
          roles: ['admin', 'manager'],
        },
        {
          p: "A record with identity documents is always the one kept. Links to the removed record open the record kept, and its **Changes** show both records' history.",
          roles: ['admin', 'manager'],
        },
        { shots: [{ name: 'merge-employees', alt: 'Merge Employees: the record kept and the value kept in each row' }], roles: ['admin', 'manager'] },
        {
          shots: [
            { name: 'employees', alt: 'The People list' },
            { name: 'employee', alt: 'An employee opened from the People list, with the items given' },
          ],
        },
        { shots: [{ name: 'employee-page', alt: "The employee's page: the items given beside their sizes, photos and documents" }], devices: ['desktop'] },
      ],
    },
    {
      id: 'catalogue',
      title: 'Item Catalogue and Item Sets',
      blocks: [
        {
          p: "Each catalogue item has a price, a service period and a size group. Orders show and total the price. You can't order an item without a price or service period. Changing a price never alters existing orders.",
        },
        { p: "An item can also have a **Purchase price**: what we pay the supplier. It is optional, never needed to order, and orders don't show it. An open item shows both prices and how they changed, and its **Changes**, closed at first, list who changed the item, and when." },
        { p: 'An item may name its **Supplier**, the company it is bought from. An open item shows it, or **No supplier**.' },
        {
          p: 'Click an item to open it beside the list. `J` and `K` move between items, and `Esc` closes it. An item without a price or service period is marked **Incomplete**; point at the mark to see which is missing.',
          devices: ['desktop'],
        },
        {
          p: 'Tap an item to open it; the arrow **←** at its top takes you back. An item without a price or service period is marked **Incomplete**; open it to see which is missing.',
          devices: ['phone', 'tablet'],
        },
        { p: 'An item set is a kit of items with default quantities. You apply it on Create Order in one tap. **Item Sets** shows the newest sets first.' },
        { p: 'You add and change items in **Item Catalogue**, and kits in **Item Sets**.', roles: ['admin', 'manager'] },
        { p: "On **Add Item** and **Edit Item**, choose the **Supplier** from the list administrators keep in **Administration**, on **Suppliers**, or **No supplier**. A supplier deleted there leaves its items with none.", roles: ['admin', 'manager'] },
        {
          shots: [
            { name: 'catalogue', alt: 'The Item Catalogue' },
            { name: 'item-sets', alt: 'Item Sets' },
          ],
        },
      ],
    },
    {
      id: 'export',
      title: 'Export a list',
      blocks: [
        {
          p: '**Export** saves a list as a file for a spreadsheet: **Excel (.xlsx)** or **CSV**. It is at the top of **Orders**, **People**, **Item Catalogue**, **SIM Cards** and **Equipment**. On **Item Sets**, **Replacements due** and an employee\'s **Items given** it opens the **Export** window straight away, with every row.',
        },
        {
          p: '**Export** is there only if one of your roles allows **Export data**. **Administrator**, **Manager** and **Employee** allow it, and an administrator can give it to other roles on **Roles & permissions**. Without it, no list shows **Export**.',
        },
        {
          p: 'Choose **Export** at the top of the list. Checkboxes appear beside the rows, and a bar above the list says what you are doing and how many rows are ticked, such as **Export People · 3 selected**. While it is there, clicking a row ticks it instead of opening it, and the row\'s own buttons are hidden. The box at the top of the column ticks every row shown.',
          devices: ['tablet', 'desktop'],
        },
        {
          p: 'Open **⋯** at the top and choose **Export**. Each row gets a checkbox on its left, and a bar at the bottom says how many are ticked. While it is there, tapping a row ticks it instead of opening it.',
          devices: ['phone'],
        },
        {
          ul: [
            '**Export 3…** exports the rows you ticked.',
            '**Export all 142…** exports every row the tab and search show. On **Orders**, **SIM Cards** and **Equipment**, which show a page at a time, it is **Export all 70 matching…**: every page that matches the filters.',
            '**Cancel** leaves without exporting, and the checkboxes go away.',
          ],
        },
        { p: '`Esc` leaves too.', devices: ['desktop'] },
        {
          p: 'The **Export** window names the rows you picked, such as **3 selected**; **Change** takes you back to the list to pick again. Tick the columns you want (those the screen shows are ticked already), choose **Excel (.xlsx)** or **CSV**, then **Export (3)**. The file, such as `People 2026-11-20.xlsx`, downloads with the rows in the list\'s order and the column names in your language. It holds only what you can see on the screen.',
        },
        { p: 'In **Administration** the same **Export** is on **Users**, **Roles & permissions**, **Suppliers**, **Companies**, **Manage apps**, and on **Security**\'s **Signed-in devices** and **System**\'s **Errors**.', roles: ['admin'] },
      ],
    },
    {
      id: 'share',
      title: 'Share a few employees',
      blocks: [
        {
          p: 'To send a few people\'s details to someone outside the app, such as a supplier, use the **Export** window on **People**. Under **How**, beside the files, are two ways to share up to 10 people: **Copy as Text** and **Share Link**.',
        },
        {
          p: 'Choose **Export** at the top of **People**, tick the people, then **Export 3…**. Tick the columns to send, then choose how.',
          devices: ['tablet', 'desktop'],
        },
        {
          p: 'Open **⋯** at the top of **People**, choose **Export**, tick the people, then **Export 3…**. Tick the columns to send, then choose how.',
          devices: ['phone'],
        },
        {
          ul: [
            '**Copy as Text** copies the people as plain text, one after another, with a line for each column, such as **Shoe size: 43**. Paste it into an e-mail or a WhatsApp chat. Nothing is kept in the app. If your browser will not copy, the text is shown selected, for you to copy yourself.',
            '**Share Link** makes a link that anyone who has it can open, without signing in. Give it a **Name**, which only you see, choose how long it stays open (**1 day**, **7 days** or **30 days**), then **Create Link (3)**. Choose **Copy Link** and send it. The link is shown only this once.',
          ],
        },
        { shots: [{ name: 'share-link', alt: 'The Export window with Share Link chosen: its name and how long it opens' }] },
        {
          p: 'A link shows the people as they were when you shared them, with only the columns you ticked and only what you can see yourself. Later changes to an employee do not reach it.',
        },
        { shots: [{ name: 'shared-page', alt: 'A shared link opened on a phone', phone: true }] },
        {
          p: 'Sharing takes up to 10 people; with more ticked, the window says so. Anyone can share. Someone whose roles do not allow **Export data** sees **Share** at the top of **People** instead of **Export**, and the window offers only the two ways to share.',
        },
        {
          p: '**Shared Links** lists the links you have shared that are still open, with their name, how many people, when you shared them and until when they open. Open it from **⋯** at the top of **People**, or with **Search**. **Revoke** closes a link at once, after asking, and deletes the details it held. A link also closes by itself when its time is up, and its details are deleted then.',
        },
        { shots: [{ name: 'shared-links', alt: 'Shared Links, with Revoke' }] },
        { p: 'Each link made and revoked is on the **Audit log**.', roles: ['admin'] },
      ],
    },
    {
      id: 'assets',
      title: 'Company Assets',
      blocks: [
        {
          p: '**Company Assets** records the SIMs, equipment and furniture the company gives employees: where each one is, who holds it, and the signed form for each giving. It has two screens: **SIM Cards**, and **Equipment**, for equipment and furniture alike, which only those given the **Equipment Assignments** role see. Each item is one record with its own inventory number, so three identical laptops are three assets.',
        },
        { p: 'Open it from **More**. If you also see **Equipment**, it and **SIM Cards** are listed under it.', devices: ['phone'] },
        { p: 'Open it from the rail. If you also see **Equipment**, the switch at the top of the screen moves between it and **SIM Cards**.', devices: ['tablet'] },
        { p: 'Open it from the sidebar, or press `G` then `A`. If you also see **Equipment**, it and **SIM Cards** are listed under **Company Assets**: choose one to open it. Choosing **Company Assets** hides or shows them.', devices: ['desktop'] },
        { p: 'The **Company Assets** card on the Dashboard shows the same figures. Choose one to open that screen on its tab.', roles: ['admin', 'manager'] },
        {
          p: 'The tabs above the list count the SIMs: **All**, **In Office** and **With Employees**. **Equipment** adds **Not Returned**; its counts overlap, since an item not returned is still with an employee. Search by number or employee, and filter by location, provider and documents, or by category for equipment. A SIM or an item you choose opens beside the list, or in its place on a narrower screen. Both lists start with the SIMs or items added most recently (**Newest first**); a column heading or the sort button sorts them another way.',
          devices: ['tablet', 'desktop'],
        },
        {
          p: 'The tabs above the list count the SIMs: **All**, **In Office** and **With Employees**. **Equipment** adds **Not Returned**; its counts overlap, since an item not returned is still with an employee. Search by number or employee; **Filters** holds location, provider and documents, or category for equipment. Tap a SIM or an item to open it; the arrow **←** at its top takes you back. Both lists start with the SIMs or items added most recently (**Newest first**); a column heading or the sort button sorts them another way.',
          devices: ['phone'],
        },
        {
          p: "A SIM's **Status** is what the provider confirms: **Not Activated**, **Active** or **Blocked**. It is separate from where the card is and who holds it: blocking a card does not return it, and returning it does not change its status.",
        },
        { shots: [{ name: 'assets', alt: 'SIM Cards: the tabs with their counts, the search and filters, and each SIM with its holder' }] },
        {
          p: "**Preview PDF** on **SIM Cards** (under **⋯** on a phone) shows the list as a PDF to print: every SIM the tabs, search and filters keep, not only the first page, in the list's order. Each page names the list, the date and time it was printed, the filters and the order. It is in the **Language** chosen on your account, and dates are written **2026 10 15**. From the preview, **Print** prints it, **Download PDF** saves it and **Open in New Tab** opens it in your browser's own viewer. Where the browser cannot show a PDF in the app, as on many phones, it offers the last two.",
        },
        {
          p: '**Add SIM** registers a card as it arrives from the provider. Its SIM No., provider and inventory number, the next one suggested, are needed now; the phone number, plan and non-return value can wait until it is given. The provider is chosen from the list an administrator keeps in **Administration**, on **Settings**, with the default one already chosen; while that list is empty, you type it. The non-return value set there is filled in, and you can change or clear it. On **Equipment**, **Add Asset** registers one item: its name and category, which suggests its number, such as `PC-000003`.',
          roles: ['admin', 'manager'],
        },
        { p: "**Change Status** records the status the provider confirmed. It does not activate or block the card: email the provider for that.", roles: ['admin', 'manager'] },
        { p: 'To change several cards at once, choose **Change Status…** at the top (under **⋯** on a phone, or while a card is open), tick the cards, then choose their status in the bar. **Cancel** leaves without changing any.', roles: ['admin', 'manager'] },
        { p: 'To give a SIM or an item, follow the three steps on **Give SIM** or **Give Asset**:', roles: ['admin', 'manager'] },
        {
          ol: [
            "Open it and choose **Give SIM** or **Give Asset**. On an employee's page, the same button beside **Given SIM** or **Equipment** starts from the employee and lists what is in the office.",
            "**Who and when**: choose the employee and the given date, today or earlier. A SIM's plan is optional; its non-return value is on the form, so it is needed.",
            "**Print the form and have it signed**: **Print Form** prints the assignment form from this page, with no new tab, and **Download PDF** saves the same form as a file. Have the employee sign the paper, then tick **The employee has signed the printed form**.",
            '**Hand over the SIM** or **Hand over the item**: choose **Give SIM** or **Give Asset**. It records the holder, the location and the signed form at once.',
          ],
          roles: ['admin', 'manager'],
        },
        {
          p: "Each step opens when the one before it is done, and the line beside the button says what is left. Once the form is printed, the employee and date fold into one line; **Change** opens them again. A card in the office can be given unless it is **Blocked**: a **Not Activated** card can go to the employee before the provider activates it, and once it is activated, change its status to **Active**. A card without a phone number yet can be given too; its form leaves the number blank. If the form changes after printing, the tick is cleared: print it again and have it signed. Closed or reloaded after printing, Give SIM opens again with the details and the printed form. Furniture and other items are given without a form, in two steps.",
          roles: ['admin', 'manager'],
        },
        {
          shots: [
            { name: 'asset', alt: "A SIM's page: its status, holder and assignments" },
            { name: 'give-asset', alt: 'Give SIM: the details done, the form printed and signed, ready to give' },
          ],
          roles: ['admin', 'manager'],
        },
        { shots: [{ name: 'asset', alt: "A SIM's page: its status, holder and assignments" }], roles: ['employee'] },
        {
          p: 'A SIM\'s or an item\'s actions are in the bar under its numbers. The main one keeps its words: **Give SIM** or **Give Asset** in the office, **Return** while someone holds it. Then come icons: the key, **Show PIN and PUK**, and, while it is held, the printer, **Print Form**, which prints its form again. Point at an icon to see its name; on a touch screen, **⋯** lists them by name too. **⋯** also holds **Edit**, **Prepare Activation Email** and **Prepare Blocking Email**, and, last, **Mark as Not Returned**.',
          roles: ['admin', 'manager'],
        },
        {
          p: "**Show PIN and PUK**, the key among a SIM's actions, shows its PIN and PUK: the SIM's numbers, each code large with a button to copy it, and when it was recorded. Everyone who sees SIM cards has it, and no password is asked. Each time is recorded in the SIM's **Changes**, never the codes themselves. **Done** closes it; it also closes by itself after a minute, or when you leave the tab. On a SIM without PIN and PUK the key is greyed out.",
        },
        { shots: [{ name: 'sim-codes', alt: "Show PIN and PUK: the SIM's PIN and PUK, each with its copy button" }] },
        { p: 'On an assignment with a form, the card\'s page says **Signed Copy Uploaded**, with the scan to download, or **Signed Copy Missing**. The **Documents** filter finds the missing ones.' },
        { p: 'Once the employee has signed, scan or photograph the form and choose **Upload Signed Form** under its assignment: a PDF, JPEG or PNG of up to 10 MB. A photo\'s location and camera details are removed. Uploading again keeps the earlier copies, under the newest.', roles: ['admin', 'manager'], devices: ['tablet', 'desktop'] },
        { p: 'Once the employee has signed, choose **Upload Signed Form** under its assignment, then take a photo of the form or choose a file: a PDF, JPEG or PNG of up to 10 MB. A photo\'s location and camera details are removed. Uploading again keeps the earlier copies, under the newest.', roles: ['admin', 'manager'], devices: ['phone'] },
        { shots: [{ name: 'signed-copy', alt: 'An assignment with its signed copy uploaded' }] },
        { p: 'The signed copies, and a PDF of each form, are also kept in the **Document Vault**, linked to the SIM or item and the employee.', roles: ['admin', 'manager'] },
        {
          p: 'When it is physically back in the office, choose **Return**: **Register SIM Return** or **Register Asset Return** then puts it there. Each giving and return stays on its page under **Assignments**, with **Print form again** and **Download PDF** for its form. Printing, each PDF downloaded and the blocking email are recorded in its **Changes**, closed at first; choose **Changes** to open them.',
          roles: ['admin', 'manager'],
        },
        {
          p: 'Leaving never returns anything. When an employee does not give a card back, **Mark as Not Returned** records where it is: still with them, or unknown. It stays theirs until it comes back. **Prepare Blocking Email** then gives the text to copy into your own email to the provider; once they confirm, choose **Blocked** in **Change Status**.',
          roles: ['admin', 'manager'],
        },
        { p: 'Search finds a SIM by its SIM, phone or inventory number, and an item by its inventory number.' },
      ],
    },
    {
      id: 'sim-scan',
      title: 'Scan SIMs',
      roles: ['admin', 'manager'],
      blocks: [
        {
          p: '**Scan SIMs** adds newly received SIMs from their cards: the SIM No. is read from the barcode on the front, the PIN and PUK from the back. It is an app of its own, still on trial, for those who manage Company Assets: open it from **Apps**. **SIM Cards** at its top takes you back to Workwear & Equipment.',
        },
        {
          p: "**For every SIM** shows what the cards share: the provider, plan and non-return value from **Settings**, the received date and a comment. The pencil beside it changes them for this batch only.",
        },
        {
          p: 'Scan with the **Camera**, card after card: hold the front in the frame, then turn the card over for the PIN and PUK; **No Back** goes on without them. Or use **Choose Photos** for photos taken earlier: front, then back, card after card. Photos stay on this phone.',
          devices: ['phone'],
        },
        {
          p: 'Take a photo of each side: **Photo of the SIM No.**, then **Photo of the PIN and PUK**. Once the SIM No., PIN and PUK are filled in, the SIM goes to the list and the next one starts. If a digit was misread, correct it, then choose **Next SIM**. You can also scan with the **Camera**, card after card, or **Choose Photos** taken earlier.',
          devices: ['tablet', 'desktop'],
        },
        {
          p: 'The list below checks every SIM at once and says what needs fixing: a number that is not a SIM No., a last digit that does not check, the same SIM twice, or one already in **SIM Cards**. Remove a SIM that needs fixing and scan it again. **Add 2 SIMs** adds them all at once, **Not Activated**, in the Office; nothing is added while one needs fixing. A batch takes at most 100 SIMs: more are left out, and the list says so.',
        },
        { shots: [{ name: 'sim-scan', alt: 'Scan SIMs: the SIMs read from photos, checked before they are added' }] },
        {
          p: '**PIN and PUK**, at the top, finds a SIM by its SIM No. or phone number, at least 4 digits. **Show PIN and PUK** shows them, as the key on a SIM in **SIM Cards** does; each time is recorded in its **Changes**, never the codes. A SIM without them has **Add PIN and PUK**. They are kept encrypted, and never shown in a list. Shown codes hide again after a minute, or when you leave the tab. The SIMs you were scanning stay in their list while you look one up here.',
          roles: ['admin', 'manager'],
        },
      ],
    },
    {
      id: 'vault',
      title: 'Document Vault',
      roles: ['admin', 'manager'],
      blocks: [
        {
          p: "**Document Vault** keeps the company's documents: certificates, training records, invoices, asset documents and others, each linked to the employees, companies, SIMs, items or orders it is about. It also keeps, by itself, the signed assignment forms uploaded in Company Assets, a PDF of each assignment form and a PDF of each order's Items Given Record.",
        },
        { p: 'Open it from **More**.', devices: ['phone'] },
        { p: 'Open **Documents** from the rail.', devices: ['tablet'] },
        { p: 'Open it from the sidebar, below **Company Assets**.', devices: ['desktop'] },
        {
          p: "Type in **Search documents** to find a document by its title, number, the names it is linked to, its type, or the words in its file. Case and accents do not matter, and the start of a word is enough: `zuk` finds **Žukauskaitė**. When nothing matches, near spellings are listed, and the list says so. **Type** keeps one kind of document. A document you choose opens beside the list, or in its place on a narrower screen.",
        },
        { shots: [{ name: 'vault', alt: 'Document Vault: documents with their type, links and Valid until, and the search' }] },
        {
          p: "**Upload Document…** adds one: choose its **Type** and its file, a PDF, JPEG or PNG of up to 20 MB, then give it a **Title**, its dates and what it is linked to. A photo's location and camera details are removed. Some types must be linked: a certificate to an employee, an asset document to a SIM or an item.",
        },
        {
          p: "A document shows its type, its dates, its **Origin** (**Uploaded**, **Generated** or **Kept automatically**), what it is **Linked to**, and its **Versions**, newest first, each with its file to download, who added it and when. **Add Version…** adds a newer file; the earlier ones stay. **Edit…** changes its title, dates and links, and **Remove document…** removes it, after asking. Its **Changes** record each.",
        },
        { p: 'A document with **Valid until**, such as a certificate, shows **Expires soon** 30 days before that day, then **Expired**.' },
        { shots: [{ name: 'vault-document', alt: 'A certificate open beside the list: its dates, Expires soon, its links and its version' }] },
        {
          p: "Under each version, a line says how its words were read for search: **Waiting to be read**, **Read**, **No text found** or **Couldn't read**. A PDF's own text is used; a scan or a photo is read by OCR, in Lithuanian, Russian or English, in the background. **Read Again** reads it once more.",
        },
        {
          p: '**Documents**, on an employee\'s page and on a SIM\'s or an item\'s, lists the documents linked to them. **Upload Document…** there links the new one to them; **Open Document Vault** opens the whole list.',
        },
        {
          p: "Documents **Kept automatically** come from the app's own records, and cannot be changed or removed here: each copy uploaded with **Upload Signed Form**, a PDF of the assignment form when a SIM or an item is given, and a PDF of an order's Items Given Record once it is **Given**. On a kept form or record, **Verify** checks it against the record it was made from: **Matches** says the record still has the hash the copy was made with and the copy's file is unchanged.",
        },
        { shots: [{ name: 'vault-verify', alt: 'An assignment form kept automatically, checked with Verify: Matches' }] },
        {
          p: "Searching for an employee by name, or keeping one employee, also lists their **ID documents** from Personnel files above the list: each one's kind, issuing state and validity. They are not kept in the Document Vault: the name opens the employee's page at **Identity**.",
        },
        {
          p: "Each kind of document is kept as long as Lithuanian law requires, then shredded: invoices and asset documents 10 years after their date, assignment forms 10 years after the SIM or item comes back, certificates and training records 3 years after employment ends, an Items Given Record 1 year after its items' service period. Its page then shows **Kept until**. **Legal Hold…** keeps a document past that day, for an inspection or a dispute: give the last day it is held and why. A held document is neither shredded nor removed.",
        },
        {
          p: "Employment contracts, annexes, NDAs and other employment documents are seen only by those given the **Employment Documents** role; administrators see them only with it. They are **Sealed**: encrypted with a key of their own, so their titles show only on their own page. Opening a file asks for your password unless you signed in recently, and each opening is recorded. They are kept 50 years after employment ends, other employment documents 3 years.",
        },
        {
          p: "With that role, **Generate Document…** under **Documents** on an employee's page makes a document from a template: choose the template and the employment it is for, fill in what it asks, such as a salary, then **Preview**. **Generate** makes exactly what the preview showed, numbered, such as `EC-2026-0001`, kept as a locked PDF and linked to the employee and the company. If anything changes after the preview, preview it again. A template written in Word takes a few seconds longer while its PDF is made.",
        },
      ],
    },
    {
      id: 'administration',
      title: 'Administration',
      roles: ['admin'],
      blocks: [
        {
          p: "**Administration** is where you manage who may use the app and what they may do, watch over how it runs, and keep the organisation's settings. It opens on **Overview**. Its other screens are **Users**, **Roles & permissions**, **Audit log**, **Security**, **System**, **Usage**, **Settings**, **Mail Templates**, **Document Templates**, **Suppliers** and **Manage apps**.",
        },
        {
          p: 'Open it from **More**. It has a bar of its own at the bottom, with **Overview**, **Users**, **Audit** and **Security**. Its **More** holds **Roles & permissions**, **System**, **Usage**, **Settings**, **Mail Templates**, **Document Templates**, **Suppliers** and **Manage apps**, then **Apps**, **Workwear & Equipment**, which takes you back, your account and **Sign out**.',
          devices: ['phone'],
        },
        { p: 'Open it with **Admin** at the foot of the rail. It has a rail of its own; **Workwear**, at its foot, takes you back.', devices: ['tablet'] },
        { p: 'Open it with **Administration** at the foot of the sidebar. It has a sidebar of its own; **Workwear & Equipment**, at its foot, takes you back.', devices: ['desktop'] },
        {
          p: 'You are signed in to both at once, and **Sign out** in either signs you out of both. Anyone whose roles let them manage users, roles, settings or suppliers, or read the Audit log, Security, System, Usage or the backups, sees **Administration**, with only the screens their roles open.',
        },
      ],
    },
    {
      id: 'overview',
      title: 'Overview',
      roles: ['admin'],
      blocks: [
        {
          p: "**Overview** answers the question: is anything wrong? **Needs attention** lists what to look at, the most urgent first, each with a link to where it is put right. When all is well, it says **Nothing needs your attention.**",
        },
        {
          ul: [
            'A backup failed, or backups have stopped.',
            'A copied sign-in was used, or many sign-ins failed.',
            'Requests are failing, or a new kind of error appeared.',
            'The access review is due. Review access every 90 days.',
            'The Audit log does not match its seals: someone changed it behind the app.',
            'Seals are not being timestamped: the timestamp service has not answered for a day.',
          ],
        },
        { p: '**Figures**, below, show active users, who is signed in now, sign-ins today, the last 24 hours of requests, the database and the last backup.' },
        { shots: [{ name: 'overview', alt: 'Overview: what needs attention, then the figures' }] },
      ],
    },
    {
      id: 'users',
      title: 'Users',
      roles: ['admin'],
      blocks: [
        {
          ul: [
            'Add, edit or deactivate accounts. Give each account one or more roles: a user may do what any of their roles allows. **Roles & permissions** says what each role allows.',
            'The newest accounts come first; a column heading sorts them another way.',
            'A role change reaches the user within minutes, without signing in again. A deactivated user is signed out on every device.',
            'To reset a password, use **⋯ → Reset password…**.',
            "You can't deactivate your own account, or take from yourself the role that lets you manage users or roles. Someone active always holds **Administrator**.",
            'If you signed in more than 12 hours ago, the app asks you to **Confirm your password** before saving the change.',
          ],
        },
        { shots: [{ name: 'users', alt: 'The Users screen' }] },
      ],
    },
    {
      id: 'roles',
      title: 'Roles & permissions',
      roles: ['admin'],
      blocks: [
        {
          p: '**Roles & permissions** lists each role, what it allows and how many users hold it. A role is a set of permissions, such as **Manage Item Catalogue** or **Delete employees**. You give roles to users on **Users**.',
        },
        {
          ul: [
            '**Administrator**, **Manager** and **Employee** are built in. **Administrator** can do everything and cannot be changed: **View** shows what it allows. You can change what **Manager** and **Employee** allow, but not their names or descriptions, and you cannot delete them.',
            '**Export data** lets a role\'s users export lists. The built-in roles have it; a role you add has it only if you tick it. Untick it on **Manager** or **Employee** to stop them exporting. Exporting the **Audit log** is a permission of its own.',
            '**Add Role** makes a new one: a name, what it is for, and its permissions. Some permissions need another, which is ticked with them: **Manage users** needs **See users**.',
            'A change reaches the users who hold the role within minutes.',
            '**⋯ → Delete role…** deletes a role that no user holds. Take it from its users on **Users** first.',
            'If you signed in more than 12 hours ago, the app asks you to **Confirm your password** before saving the change.',
          ],
        },
        {
          shots: [
            { name: 'roles', alt: 'Roles & permissions: the built-in roles and the users holding them' },
            { name: 'role', alt: "A role's permissions, grouped, each with what it allows" },
          ],
        },
      ],
    },
    {
      id: 'audit',
      title: 'Audit log',
      roles: ['admin'],
      blocks: [
        {
          p: '**Audit log** lists every recorded change: what changed, who made it, when, and where. A change is made in **Workwear & Equipment**, in **Administration**, through an employee\'s **Confirmation link**, or by the **System** itself.',
        },
        {
          p: 'Filter by **Area**, **Change**, **Person** and dates. Click a change to open it beside the list. It shows each field before and after, and **Open in Workwear & Equipment** opens the record. **All changes to this record** narrows the list to it.',
          devices: ['desktop'],
        },
        {
          p: 'Filter by **Area**, **Change**, **Person** and dates. Tap a change to open it. It shows each field before and after, and **Open in Workwear & Equipment** opens the record. **All changes to this record** narrows the list to it.',
          devices: ['tablet'],
        },
        {
          p: '**Filters** holds the area, change, person and date filters. Tap a change to open it. It shows each field before and after, and **Open in Workwear & Equipment** opens the record. **All changes to this record** narrows the list to it.',
          devices: ['phone'],
        },
        {
          ul: [
            "**Seals**, at the top: each day's changes are sealed an hour after the day ends, with a hash that also covers the day before, so a change altered, added or removed afterwards shows. **Verify** checks every seal again; the app also checks them every hour.",
            'Each seal also gets a timestamp: a public timestamp service signs the seal with the time. A seal made again later cannot get the original time, so not even someone with access to the server can rewrite the log unnoticed. The panel says through which day the seals are timestamped.',
            'If a sealed day does not match, or its timestamp is wrong, late or missing, the Overview says so. Tell whoever runs the server, and keep the backups from before that day.',
            '**Export** (under **⋯** on a phone) downloads the changes the filters select, between two days at most a year apart, as **CSV, for a spreadsheet** or **JSON lines, for an archive**. The export is itself recorded on the Audit log.',
            'Changes are kept for years (10, unless the server is set otherwise), then deleted a day at a time.',
          ],
        },
        { shots: [{ name: 'audit-log', alt: 'Audit log: a price change open, with the fields before and after' }] },
      ],
    },
    {
      id: 'security',
      title: 'Security',
      roles: ['admin'],
      blocks: [
        { p: '**Security** has three tabs:' },
        {
          ul: [
            '**Sign-ins**: every sign-in, failed attempt, confirmed password and sign-out, with the account, the address it came from and the device. Filter by event, person and dates. A failed attempt says why, such as **Wrong password**. Sign-in records are kept 180 days.',
            "**Signed-in devices**: every browser someone is signed in on now. **Sign out** a device that is lost or not recognised: that person must sign in again there, with their password.",
            '**Access review**: every user with their roles, what those allow, and their last sign-in. Administrators, and accounts not used for 90 days, are marked. Check that each still needs their access, change it on **Users**, then choose **Mark as reviewed**. Do it every 90 days: the Overview reminds you.',
          ],
        },
        {
          p: '**Copied sign-in stopped** means someone used an old copy of a sign-in, so it was ended on every device that held it. Ask the user whether it was them. If not, have them change their password.',
        },
        {
          shots: [
            { name: 'security', alt: 'Security: sign-ins with their address and device' },
            { name: 'access-review', alt: 'The access review: users, their roles and last sign-in' },
          ],
        },
      ],
    },
    {
      id: 'system',
      title: 'System',
      roles: ['admin'],
      blocks: [
        { p: '**System** shows how the app is running. It has three tabs: **Status**, **Errors** and **Backups**.' },
        {
          ul: [
            "**Status**: whether the app is **Ready**, its version and when it started; the last 24 hours of requests, how many failed and how long they took; the database's size and latest migration; and how long sign-ins, errors and changes are kept.",
            "**Errors**: what went wrong, on the server or in someone's browser, with how many times and when last. Open one to see who met it, where and on what device. Errors are kept 30 days.",
            "**Worker**, on **Status**: the background program that reads documents' text, keeps forms and records in the Document Vault and turns Word templates into PDFs. It says whether it is running, the jobs waiting and those that failed. The **Overview** warns when jobs wait with no worker running, or fail.",
            '**Backups**: below.',
          ],
        },
        {
          p: 'When something goes wrong, the app shows a **Reference**, such as `9f2c1a7e`. The error on **Errors** shows the same reference. Pass it on to whoever runs the server: it finds the error in the server\'s log.',
        },
        {
          shots: [
            { name: 'system', alt: 'System: the app, its requests and the database' },
            { name: 'errors', alt: 'Errors: an error open, with its reference' },
          ],
        },
      ],
    },
    {
      id: 'backups',
      title: 'Backups',
      roles: ['admin'],
      blocks: [
        {
          p: "**System → Backups** shows whether the database is backed up. The backup service on the server copies the whole database on a schedule, every night unless set otherwise, and deletes old copies after the retention period.",
        },
        {
          p: 'The line at the top says whether all is well. It turns red when the last backup failed, when a scheduled one is overdue, or when the service has stopped reporting. Tell whoever runs the server.',
        },
        { p: 'A second warning shows while the backups are kept only on the server itself, because they would be lost with it.' },
        {
          ul: [
            '**Last backup** and **Next backup**: when, with the last one\'s size and how long it took.',
            '**Stored** and **Total size**: the backups kept now.',
            '**Recent backups**: every attempt, newest first, with the error of a failed one.',
            '**Settings**: the schedule, where backups are saved, how long they are kept and whether they are encrypted.',
          ],
        },
        { p: 'The settings are made on the server, and a backup is restored there too: the app only shows them.' },
        { shots: [{ name: 'backups', alt: 'Backups: the last backup, the recent ones and the settings' }] },
      ],
    },
    {
      id: 'usage',
      title: 'Usage',
      roles: ['admin'],
      blocks: [
        { p: '**Usage** shows how the apps are used. No page is tracked: everything comes from what the app records anyway.' },
        {
          ul: [
            "At the top: the people active today, in the last 7 and in the last 30 days, out of the active accounts, and today's sign-ins.",
            '**Active people per day**, by app, with a line for each role. **Sign-ins per day**, with the failed ones.',
            '**Confirmation links, last 90 days**: how many links employees were sent, opened and confirmed, and how many are still waiting, expired or were replaced.',
            '**Changes per week**, by area, darker for more, and the people who made the most.',
            '**Devices, last 30 days** and **Languages**: phones, tablets and computers with their systems and browsers, and the languages of users and employees.',
            '**Data quality, last 90 days**: employees without sizes, and items without a price or service period. Fewer is better.',
          ],
        },
        { shots: [{ name: 'usage', alt: 'Usage: active people, sign-ins and more' }] },
      ],
    },
    {
      id: 'settings',
      title: 'Settings',
      roles: ['admin'],
      blocks: [
        {
          p: "**Supplier's WhatsApp group**: enter the group's name and its invite link. In WhatsApp, open the group, tap its name, then **Invite via link** and **Copy link**.",
        },
        {
          p: '**Copy for WhatsApp** then offers to open that group, where you paste the order message. WhatsApp cannot open a group with the message already typed in. **Remove the group** goes back to opening WhatsApp without a chat chosen.',
        },
        { shots: [{ name: 'settings', alt: 'Settings: the supplier\'s WhatsApp group' }] },
        {
          p: '**SIM providers**: the providers **Add SIM** offers. Type a name and choose **Add**. Mark one as the **Default provider**, which Add SIM chooses first, or choose **No default**; the cross beside a name removes it. **Default Non-return Value (€)** is the amount Add SIM fills in for a new card, such as `25.00`; leave it empty for none. Nothing changes until you choose **Save**.',
        },
        { p: 'A card already registered keeps its provider, even one you remove from the list, and its non-return value.' },
        { shots: [{ name: 'sim-providers', alt: 'Settings: the SIM providers, one of them the default, and the default non-return value' }] },
      ],
    },
    {
      id: 'suppliers',
      title: 'Suppliers',
      roles: ['admin'],
      blocks: [
        {
          p: "**Suppliers**, in Administration, lists the companies catalogue items are bought from: each one's **Internal code**, name, where it is, how many items name it, and whom to contact. Search by code, name, city or contact. On a phone it is under **More**. The newest come first; a column heading sorts them another way.",
        },
        {
          p: "**Add Supplier** adds one. Its **Internal code**, your own short code for it, and its **Name** are required; the code must differ from every other supplier's, whatever the case. Add the rest as you know it: the **Company code** and **VAT code**, the **Bank account** (IBAN), the address with a two-letter **Country**, such as LT, the contact person, email, phone, website and notes. **Edit** changes it; every item from that supplier shows the change.",
        },
        {
          p: '**⋯ → Delete supplier…** deletes one after asking first, and says how many items name it: they are left with no supplier. Orders are not changed. **⋯ → Changes** opens the **Audit log** for that supplier.',
        },
        { p: "An item's supplier is chosen on **Edit Item**, in the Item Catalogue. Someone given **Manage Suppliers** on **Roles & permissions** sees this screen too." },
        { shots: [{ name: 'suppliers', alt: 'Suppliers: each with its internal code, place, items and contact' }] },
      ],
    },
    {
      id: 'document-templates',
      title: 'Document Templates',
      roles: ['admin'],
      blocks: [
        {
          p: "**Document Templates** holds the templates employment contracts and other documents are generated from. Each is for one type of document and in one language, which sets how dates and amounts are written. **Add Template** starts one as a draft. The list groups them by type, the newest first in each, with retired ones last.",
        },
        {
          p: "Write it in the editor as **Blocks**: headings, paragraphs, lists, tables, details and signature lines. Fields such as `{{employee.name}}` are filled in when a document is generated; **Fields** puts one where the cursor is. **Asked fields** are the values the person generating types in, such as a salary: **Add Asked Field**. **Preview** draws the template with sample values.",
        },
        { shots: [{ name: 'document-templates', alt: 'Document Templates: an employment contract template in the editor, with its fields' }] },
        {
          p: "Or write it in Word: **⋯ → Upload DOCX Template…** makes a Word document the draft, with its own layout, fonts, tables, headers and footers. Write each field in it as `{{employee.name}}`; the page lists the fields it uses and says which are not fields. **Replace DOCX…** uploads a corrected one, **Download DOCX** saves it, and **Write in the Editor Instead** goes back to blocks.",
        },
        {
          p: "**Save Draft** keeps your changes. **Publish…** makes the draft a version that never changes, which **Generate Document…** uses from then on. Every template must print `{{document.number}}`, and a Word template `{{document.hash}}` too, as it prints its own footer. **Retire…** stops offering a template; documents made from it keep naming it.",
        },
      ],
    },
    {
      id: 'manage-apps',
      title: 'Manage apps',
      roles: ['admin'],
      blocks: [
        {
          p: "**Manage apps**, in Administration, is App Launcher's list: every app and shortcut, in the launcher's order. Choose one to see where it runs, who sees it, its feedback and its **Changes**.",
        },
        {
          p: '**Register app** adds a tile: its name in each language, its slug (its short name in addresses and records, set once), whether it is an app or a shortcut to one screen of an app, its group, stage, picture and colour, and where it runs: **On this site**, with a path such as /orders/new, or **Another site**, with its https address. **Edit** changes it later.',
        },
        {
          p: "**Who sees it**: **Everyone signed in**, or people with any of the permissions you tick. Seeing a tile lets no one do more: what they can do inside an app is still decided by their roles. **POC** and **In development** show only to testers; **Retired** takes the tile away from everyone and keeps its records.",
        },
        { p: '**Move earlier** and **Move later** change its place in the launcher. **Feedback** lists what people sent from its tile, newest first.' },
        {
          p: '**Versions and channels**, for an app published in versions, such as Scan SIMs, lists its versions, newest first, and which one each channel opens: **Stable** for everyone who sees the app, **Beta** and **Preview** for testers. Each deploy publishes a new version to **Preview**. To give it to everyone, choose **⋯** beside it, then **Make Stable**; to roll back, choose **Make Stable** on an older one. **Make Beta** offers a version to testers before it becomes Stable. While Preview has a newer version than Stable, a note says so.',
        },
        { shots: [{ name: 'manage-apps', alt: 'Manage apps: Scan SIMs beside the list, with its versions and channels' }] },
      ],
    },
    {
      id: 'account',
      title: 'Your account',
      blocks: [
        {
          ul: [
            "**Language**: English, Lietuvių or Русский. The choice is saved on your account, so every device you sign in on uses it. The employee's confirmation page and the record stay in English and Russian. Dates follow your language: 2026-10-15 in English, 2026.10.15 in Lithuanian, 15.10.2026 in Russian.",
            '**Theme**: **Light**, **Dark** or **System**, which follows the device. It is kept on this device, and the sign-in page uses it too.',
            '**Change password**: your other devices are signed out, and this one stays signed in.',
            '**Signed-in devices**: every browser you are signed in on, with when it was last used. **This device** comes first. Sign out a device you no longer use or do not recognise, or choose **Sign out all other devices**.',
            '**Install app**: adds the app to this device\'s home screen, or says how. See **Install the app**.',
            { text: '**Table rows**: **Compact** fits more rows on the screen.', devices: ['desktop'] },
          ],
        },
        { shots: [{ name: 'account', alt: 'Account: language, theme and password' }, { name: 'devices', alt: 'Signed-in devices: this device and a phone' }] },
      ],
    },
    {
      id: 'install',
      title: 'Install the app',
      blocks: [
        { p: "Add the app to your phone's home screen to open it like any other app: in a window of its own, without the browser's address bar, under the name **Workwear**." },
        { p: '**Android**, in Chrome:' },
        {
          ol: [
            'Open **workwear.gavort.nl** in **Chrome** and sign in.',
            "Open your account and choose **Install app**, then **Install**. If **Install app** is not there, open Chrome's **⋮** menu and choose **Add to Home screen**.",
            'Touch and hold the **Workwear** icon for **New order**, **Orders**, **People** and **Apps**.',
          ],
        },
        { p: '**iPhone or iPad**, in Safari:' },
        {
          ol: [
            'Open **workwear.gavort.nl** in **Safari**.',
            'Tap **Share** (the square with an arrow pointing up), then **Add to Home Screen**, then **Add**.',
            'Open **Workwear** from the home screen and sign in again: there the app has its own sign-in, apart from Safari. Tick **Keep me signed in**, or the app may ask you to sign in each time it is closed.',
          ],
        },
        { p: 'On a computer, Chrome and Edge can install it too: choose **Install app** on your account. Opened from the home screen, your account says **You are using the app from the home screen.**' },
        {
          ul: [
            'When a new version of the app is ready, a note at the bottom says **A new version of the app is ready.** Finish what you are typing, then choose **Reload**.',
            'Without a connection, the app shows **The server cannot be reached**. It opens the page again by itself once you are back online, or choose **Retry**.',
            'The icon\'s shortcuts are in the language you used when you added the app. After changing your language, remove the app from the home screen and add it again.',
          ],
        },
      ],
    },
    {
      id: 'shortcuts',
      title: 'Search and shortcuts',
      titleOn: { phone: 'Search', tablet: 'Search' },
      blocks: [
        { p: 'Open **More**, then **Search**, to find record numbers, employees, items, company assets, documents and screens. For example, type a name, then choose **New order for …**.', devices: ['phone'] },
        { p: '**Search**, at the top of the rail, finds record numbers, employees, items, company assets, documents and screens. For example, type a name, then choose **New order for …**.', devices: ['tablet'] },
        {
          keys: [
            ['`⌘K` / `Ctrl K`', 'Search record numbers, employees, items, company assets, documents and screens. For example, type a name, then choose **New order for …**.'],
            ['`/`', 'Go to the search or Add Item field.'],
            ['`G` then `D` `O` `H` `E` `A` `C` `S` `U`', 'Go to Dashboard, Create Order, Orders, People, Company Assets, Catalogue, Item Sets or Users (in Administration).'],
            ['`J` / `K`, `Esc`', 'Move through Orders, SIM Cards, Equipment or the Item Catalogue, or close the one open. `Esc` also leaves Export and Change Status… without doing anything.'],
            ['`⌘/Ctrl` `Enter`', 'On Create Order, review the order.'],
            ['`?`', 'Show all shortcuts.'],
          ],
          devices: ['desktop'],
        },
        { shots: [{ name: 'palette', alt: 'The ⌘K search finding an employee' }] },
      ],
    },
  ],
  footer: 'The screenshots show demo data. Item names are data, so they show as entered.',
}
