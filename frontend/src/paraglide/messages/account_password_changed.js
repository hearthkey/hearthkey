/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Account_Password_ChangedInputs */

const en_account_password_changed = /** @type {(inputs: Account_Password_ChangedInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Password changed. Your other sessions have been signed out.`)
};

const en_xa2_account_password_changed = /** @type {(inputs: Account_Password_ChangedInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Þàššŵòŕð çĥàñĝèð. Ýòùŕ òťĥèŕ šèššìòñš ĥàѵè ƀèèñ šìĝñèð òùť. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Password changed. Your other sessions have been signed out." |
*
* @param {Account_Password_ChangedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_password_changed = /** @type {((inputs?: Account_Password_ChangedInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Account_Password_ChangedInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_account_password_changed(inputs)
	return en_account_password_changed(inputs)
});