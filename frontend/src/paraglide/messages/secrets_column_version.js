/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_Column_VersionInputs */

const en_secrets_column_version = /** @type {(inputs: Secrets_Column_VersionInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Version`)
};

const en_xa2_secrets_column_version = /** @type {(inputs: Secrets_Column_VersionInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ѵèŕšìòñ ъеz]`)
};

/**
* | output |
* | --- |
* | "Version" |
*
* @param {Secrets_Column_VersionInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_column_version = /** @type {((inputs?: Secrets_Column_VersionInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Column_VersionInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_column_version(inputs)
	return en_secrets_column_version(inputs)
});