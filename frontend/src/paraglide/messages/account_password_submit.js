/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Account_Password_SubmitInputs */

const en_account_password_submit = /** @type {(inputs: Account_Password_SubmitInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Change password`)
};

const en_xa2_account_password_submit = /** @type {(inputs: Account_Password_SubmitInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Çĥàñĝè þàššŵòŕð ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Change password" |
*
* @param {Account_Password_SubmitInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_password_submit = /** @type {((inputs?: Account_Password_SubmitInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Account_Password_SubmitInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_account_password_submit(inputs)
	return en_account_password_submit(inputs)
});