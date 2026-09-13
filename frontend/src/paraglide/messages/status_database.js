/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Status_DatabaseInputs */

const en_status_database = /** @type {(inputs: Status_DatabaseInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Database`)
};

const en_xa2_status_database = /** @type {(inputs: Status_DatabaseInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ðàťàƀàšè ъеz]`)
};

/**
* | output |
* | --- |
* | "Database" |
*
* @param {Status_DatabaseInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_database = /** @type {((inputs?: Status_DatabaseInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Status_DatabaseInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_status_database(inputs)
	return en_status_database(inputs)
});