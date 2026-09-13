/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Account_Confirm_PasswordInputs */

const en_account_confirm_password = /** @type {(inputs: Account_Confirm_PasswordInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Confirm new password`)
};

const en_xa2_account_confirm_password = /** @type {(inputs: Account_Confirm_PasswordInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Çòñƒìŕɱ ñèŵ þàššŵòŕð ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Confirm new password" |
*
* @param {Account_Confirm_PasswordInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_confirm_password = /** @type {((inputs?: Account_Confirm_PasswordInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Account_Confirm_PasswordInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_account_confirm_password(inputs)
	return en_account_confirm_password(inputs)
});