/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_TitleInputs */

const en_secrets_title = /** @type {(inputs: Secrets_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Secrets`)
};

const en_xa2_secrets_title = /** @type {(inputs: Secrets_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Šèçŕèťš ъеz]`)
};

/**
* | output |
* | --- |
* | "Secrets" |
*
* @param {Secrets_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_title = /** @type {((inputs?: Secrets_TitleInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_TitleInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_title(inputs)
	return en_secrets_title(inputs)
});