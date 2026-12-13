import { plural } from '@ppe/i18n'

/** Item Catalogue, an item's own page, and Item Sets. */
export const catalogue = {
  // Size groups, as the item form and lists name them.
  clothing: 'Clothing',
  shoes: 'Shoes',
  noSize: 'No size',

  // The list
  title: 'Item Catalogue',
  description: 'Current names, prices and service periods. Orders keep the values they were placed with.',
  addItem: 'Add Item',
  show: 'Show',
  statusAll: 'All',
  statusActive: 'Active',
  statusIncomplete: 'Incomplete',
  statusInactive: 'Inactive',
  noItems: 'No items yet.',
  noActiveItems: 'No active items.',
  noIncompleteItems: 'No incomplete items.',
  noInactiveItems: 'No inactive items.',
  colItem: 'Item',
  colDetails: 'Details',
  sizeGroup: 'Size group',
  accountingPrice: 'Price',
  purchasePrice: 'Purchase price',
  servicePeriod: 'Service period',
  colStatus: 'Status',
  displayOrder: 'Display order',
  actions: 'Actions',
  // Moving an item in the display order, by its handle
  moveItem: (name: string) => `Move ${name}`,
  moveHint: 'Drag to change where the item comes in Add Item, or use the up and down arrow keys.',
  movedTo: (name: string, place: number, of: number) => `${name} moved to place ${place} of ${of}.`,
  // An item's status badges
  active: 'Active',
  inactive: 'Inactive',
  incomplete: 'Incomplete',
  // Why an item is Incomplete, one line per missing value: the badge's tooltip in the list and the item's page.
  // Each is what is wrong, then how to put it right.
  priceMissing: { title: 'Price is missing.', detail: 'An authorised user must specify the price in Edit Item.' },
  periodMissing: { title: 'Service period is missing.', detail: 'An authorised user must specify the service period in Edit Item.' },
  deactivateItem: 'Deactivate item…',
  activateItem: 'Activate item',
  confirmDeactivate: (name: string) => `Deactivate ${name}? It will no longer be offered in Add Item. Orders that hold it keep it.`,

  // Add Item / Edit Item
  editItem: 'Edit Item',
  formDescription: 'An item without a price or service period cannot be ordered until both are set.',
  itemName: 'Item name',
  manufacturerModel: 'Manufacturer / model',
  supplier: 'Supplier',
  noSupplier: 'No supplier',
  /** The tag beside an item's name: its supplier's internal code, read out with these words; pointing at it names the supplier. */
  supplierCode: "Supplier's code",
  supplierNamed: (name: string) => `Supplier: ${name}`,
  supplierHint: 'The company the item is bought from. Suppliers are added on Administration’s Suppliers.',
  sizeGroupHint: "Clothing and shoe items take the employee's size; no-size items (gloves, helmets) have none.",
  purchasePriceEuro: 'Purchase price (€)',
  purchasePriceHint: 'What we pay the supplier. Optional.',
  accountingPriceEuro: 'Price (€)',
  accountingPriceHint: 'Shown on orders.',
  pricesNeedPermission: 'Changing prices takes the permission Change Item prices.',
  pricePlaceholder: '0.00',
  servicePeriodMonths: 'Service period (months)',
  displayOrderHint: 'Lower comes first in Add Item.',
  picture: 'Picture',
  /** Under the item form's pictures: the size group the chosen one gives the item. */
  pictureSizeGroup: (group: string) => `Size group: ${group}, set by the picture.`,
  // Pictures: each picture's size group
  pictures: 'Pictures',
  picturesDescription: 'Each picture sets the size group of every item that has it. Orders keep the size group they were placed with.',
  pictureItems: (n: number) => (n === 0 ? 'No items' : plural(n, { one: '# item', other: '# items' })),
  pictureSizeGroupFor: (picture: string) => `Size group for ${picture}`,
  pictureChanges: (n: number) => plural(n, { one: 'Changes the size group of # item.', other: 'Changes the size group of # items.' }),
  activeInAddItem: 'Active (offered in Add Item)',
  priceInvalid: 'Enter a price like 49.99.',
  periodInvalid: 'Whole months, at least 1.',
  rankInvalid: 'A whole number, 0 or more.',
  itemNameTaken: 'An item with this name already exists.',
  // The pictograms the item form offers
  icons: {
    shoes: 'Shoes',
    jacket: 'Jacket',
    insulated_jacket: 'Insulated jacket',
    trousers: 'Trousers',
    vest: 'Vest',
    gloves: 'Gloves',
    helmet: 'Helmet',
    welding_helmet: 'Welding helmet',
    glasses: 'Glasses',
    ear: 'Ear protection',
    mask: 'Mask',
    other: 'Other',
  },

  // An item's page
  incompleteNote: 'Without a price and a service period this item cannot be ordered: Mark as Ordered refuses it.',
  // Why an item or a set is Inactive: its badge's list, as Incomplete's.
  inactiveIssue: { title: 'Not offered in Add Item.', detail: 'Orders that hold it keep it.' },
  setInactiveIssue: 'Not offered in Create Order.',
  itemDetails: 'Item details',
  // The item open beside the list
  item: 'Item',
  closeItem: 'Close item',
  nextOrPreviousItem: 'next or previous item',
  added: 'Added',
  // Export (lib/catalogue-export.ts, lib/item-set-export.ts): the file's columns beyond the screen's own words.
  exportColumns: {
    itemSet: 'Item set',
    setStatus: 'Set status',
    defaultQuantity: 'Default quantity',
    lineTotal: 'Line total (€)',
  },
  lastChanged: 'Last changed',
  priceHistory: 'Price history',
  priceHistoryIntro: 'Changes to the price, purchase price and service period, newest first. Orders keep the values they were placed with.',
  noPriceHistory: 'No price history is recorded for this item.',
  stepAdded: 'Added',
  priceAndPeriodChanged: 'Price and service period changed',
  pricesChanged: 'Prices changed',
  accountingPriceChanged: 'Price changed',
  purchasePriceChanged: 'Purchase price changed',
  periodChanged: 'Service period changed',
  /** Follows the date and name of a price step. */
  stepPeriod: (period: string) => ` · service period ${period}`,
  stepPeriodChange: (from: string, to: string) => ` · service period ${from} → ${to}`,
  stepPurchase: (price: string) => ` · purchase price ${price}`,
  stepPurchaseChange: (from: string, to: string) => ` · purchase price ${from} → ${to}`,
  orders: 'Orders',
  ordersIntro: (tz: string | undefined) =>
    `Orders with this item, newest activity first, as recorded on each order.${tz ? ` Dates are shown in ${tz}.` : ''}`,
  notOrdered: 'This item has not been ordered yet.',
  ordersSummary: (total: number, given: number, onOrder: number) =>
    plural(total, { one: `# order: ${given} given, ${onOrder} on order.`, other: `# orders: ${given} given, ${onOrder} on order.` }),
  /** An order's line on the item pane: its size, and how many. */
  orderSize: (size: string) => `Size ${size}`,
  orderQuantity: (n: number) => `× ${n}`,
  receipt: (record: string) => `Receipt ${record}`,
  itemSets: 'Item Sets',
  itemSetsIntro: 'Sets that add this item when applied in Create Order, with their default quantity.',
  noSetHolds: 'No item set holds this item.',
  openItemSets: 'Open Item Sets',

  // Item Sets
  setsTitle: 'Item Sets',
  setsDescription: 'Presets for Apply Item Set. Sizes and prices are resolved fresh each time a set is applied.',
  addItemSet: 'Add Item Set',
  noSets: 'No item sets yet.',
  confirmDeleteSet: (name: string) => `Delete item set “${name}”?`,
  deletedItem: 'Deleted item',
  /** After an item's name in a set. */
  inactiveSuffix: ' (inactive)',
  useInNewOrder: 'Use in new order',
  useInNewOrderFor: (name: string) => `Use ${name} in a new order`,
  deleteItemSet: 'Delete item set…',
  /** After "3 items · €114.98". */
  atTodaysPrices: " at today's prices",
  withoutUnpriced: ' without the items that have no price',
  editItemSet: 'Edit Item Set',
  setName: 'Name',
  setDescription: 'Description',
  activeInCreateOrder: 'Active (offered in Create Order)',
  itemsInDisplayOrder: 'Items, in display order',
  defaultQuantityFor: (name: string) => `Default quantity for ${name}`,
  moveUp: (name: string) => `Move ${name} up`,
  moveDown: (name: string) => `Move ${name} down`,
  remove: (name: string) => `Remove ${name}`,
  itemToAdd: 'Item to add',
  chooseItem: 'Choose an item…',
  quantitiesInvalid: 'Quantities must be whole numbers of at least 1.',
  setNameTaken: 'An item set with this name already exists.',
}

export type CatalogueText = typeof catalogue
