/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ name: NonNullable<unknown> }} Account_Menu_LabelInputs */

const en_account_menu_label = /** @type {(inputs: Account_Menu_LabelInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`Account: ${i?.name}`)
};

const en_xa2_account_menu_label = /** @type {(inputs: Account_Menu_LabelInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[Àççòùñť: ${i?.name} ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Account: {name}" |
*
* @param {Account_Menu_LabelInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_menu_label = /** @type {((inputs: Account_Menu_LabelInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Account_Menu_LabelInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_account_menu_label(inputs)
	return en_account_menu_label(inputs)
});