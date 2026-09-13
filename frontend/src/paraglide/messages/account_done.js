/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Account_DoneInputs */

const en_account_done = /** @type {(inputs: Account_DoneInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Done`)
};

const en_xa2_account_done = /** @type {(inputs: Account_DoneInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ðòñè ъеz]`)
};

/**
* | output |
* | --- |
* | "Done" |
*
* @param {Account_DoneInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_done = /** @type {((inputs?: Account_DoneInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Account_DoneInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_account_done(inputs)
	return en_account_done(inputs)
});