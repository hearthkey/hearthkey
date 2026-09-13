/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Status_Database_OkInputs */

const en_status_database_ok = /** @type {(inputs: Status_Database_OkInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`ok`)
};

const en_xa2_status_database_ok = /** @type {(inputs: Status_Database_OkInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[òķ ъеz]`)
};

/**
* | output |
* | --- |
* | "ok" |
*
* @param {Status_Database_OkInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_database_ok = /** @type {((inputs?: Status_Database_OkInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Status_Database_OkInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_status_database_ok(inputs)
	return en_status_database_ok(inputs)
});