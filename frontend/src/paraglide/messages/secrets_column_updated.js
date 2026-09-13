/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_Column_UpdatedInputs */

const en_secrets_column_updated = /** @type {(inputs: Secrets_Column_UpdatedInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Updated`)
};

const en_xa2_secrets_column_updated = /** @type {(inputs: Secrets_Column_UpdatedInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ùþðàťèð ъеz]`)
};

/**
* | output |
* | --- |
* | "Updated" |
*
* @param {Secrets_Column_UpdatedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_column_updated = /** @type {((inputs?: Secrets_Column_UpdatedInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Column_UpdatedInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_column_updated(inputs)
	return en_secrets_column_updated(inputs)
});