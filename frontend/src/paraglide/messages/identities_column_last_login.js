/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_Column_Last_LoginInputs */

const en_identities_column_last_login = /** @type {(inputs: Identities_Column_Last_LoginInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Last login`)
};

const en_xa2_identities_column_last_login = /** @type {(inputs: Identities_Column_Last_LoginInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Łàšť łòĝìñ ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Last login" |
*
* @param {Identities_Column_Last_LoginInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_column_last_login = /** @type {((inputs?: Identities_Column_Last_LoginInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Column_Last_LoginInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_column_last_login(inputs)
	return en_identities_column_last_login(inputs)
});