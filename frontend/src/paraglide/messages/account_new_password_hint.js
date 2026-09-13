/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Account_New_Password_HintInputs */

const en_account_new_password_hint = /** @type {(inputs: Account_New_Password_HintInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`at least 8 characters`)
};

const en_xa2_account_new_password_hint = /** @type {(inputs: Account_New_Password_HintInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[àť łèàšť 8 çĥàŕàçťèŕš ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "at least 8 characters" |
*
* @param {Account_New_Password_HintInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_new_password_hint = /** @type {((inputs?: Account_New_Password_HintInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Account_New_Password_HintInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_account_new_password_hint(inputs)
	return en_account_new_password_hint(inputs)
});