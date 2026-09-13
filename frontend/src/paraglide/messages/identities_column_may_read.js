/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_Column_May_ReadInputs */

const en_identities_column_may_read = /** @type {(inputs: Identities_Column_May_ReadInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`May read`)
};

const en_xa2_identities_column_may_read = /** @type {(inputs: Identities_Column_May_ReadInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ṁàý ŕèàð ъеz]`)
};

/**
* | output |
* | --- |
* | "May read" |
*
* @param {Identities_Column_May_ReadInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_column_may_read = /** @type {((inputs?: Identities_Column_May_ReadInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Column_May_ReadInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_column_may_read(inputs)
	return en_identities_column_may_read(inputs)
});