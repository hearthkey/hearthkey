/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_History_TitleInputs */

const en_secrets_history_title = /** @type {(inputs: Secrets_History_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`History`)
};

const en_xa2_secrets_history_title = /** @type {(inputs: Secrets_History_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ĥìšťòŕý ъеz]`)
};

/**
* | output |
* | --- |
* | "History" |
*
* @param {Secrets_History_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_history_title = /** @type {((inputs?: Secrets_History_TitleInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_History_TitleInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_history_title(inputs)
	return en_secrets_history_title(inputs)
});